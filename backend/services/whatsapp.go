package services

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"farmasi/backend/config"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

// Gateway WhatsApp (WA Web, ditautkan lewat scan QR). Berjalan di dalam backend, jadi tidak ada program lain
// yang perlu dipasang di server, dan tidak membuka port / alamat baru yang bisa diakses dari luar.
//   - Kunci sesi disimpan di PostgreSQL, skema terpisah (wa_gateway): tetap tersambung setelah server dinyalakan ulang.
//   - Pesan masuk tidak dibaca, tidak dicatat, dan tidak disimpan ke tabel ERP.
//   - Hanya satu proses yang boleh memakai sesi (kunci di database), supaya sambungan tidak saling rebut.
//   - WA_GATEWAY=off di .env mematikan gateway (wajib untuk server uji yang memakai salinan database).

const (
	WaOff          = "MATI"
	WaUnlinked     = "BELUM_TERHUBUNG"
	WaPairing      = "SCAN_QR"
	WaConnecting   = "MENYAMBUNG"
	WaConnected    = "TERHUBUNG"
	waSchema       = "wa_gateway"
	waLockKey      = 730215501
	waPairingLimit = 3 * time.Minute
)

var ErrWaNotConnected = errors.New("WhatsApp belum terhubung")

type WaStatus struct {
	State string `json:"state"`
	Phone string `json:"phone"`
	Name  string `json:"name"`
	QR    string `json:"-"`
	Error string `json:"error"`
}

type waGateway struct {
	mu        sync.Mutex
	started   bool
	container *sqlstore.Container
	client    *whatsmeow.Client
	pairStop  context.CancelFunc
	state     string
	qr        string
	lastErr   string
	lock      *sql.Conn

	OnReceipt func(ids []string, read bool) // pesan diterima / dibaca
	OnProblem func(msg string)              // sambungan diputus dari HP, nomor dibatasi, dsb.
}

var WhatsApp = &waGateway{state: WaOff}

// waLogger: hanya peringatan & galat yang ditulis ke log server, tanpa isi pesan.
type waLogger struct{ mod string }

func (l waLogger) Errorf(m string, a ...any) {
	log.Printf("[WA %s] ERROR "+m, append([]any{l.mod}, a...)...)
}
func (l waLogger) Warnf(m string, a ...any)  {}
func (l waLogger) Infof(string, ...any)      {}
func (l waLogger) Debugf(string, ...any)     {}
func (l waLogger) Sub(m string) waLog.Logger { return waLogger{l.mod + "/" + m} }

// Start dipanggil sekali saat server menyala. Kegagalan di sini tidak menghentikan ERP.
func (g *waGateway) Start(cfg *config.Config, main *sql.DB) {
	if strings.EqualFold(os.Getenv("WA_GATEWAY"), "off") {
		g.fail(WaOff, "Gateway WhatsApp dimatikan (WA_GATEWAY=off)")
		return
	}
	g.set(WaConnecting, "")
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[WA] panic: %v", r)
				g.fail(WaOff, "Gateway WhatsApp berhenti karena kesalahan")
			}
		}()
		for !g.acquireLock(main) {
			g.fail(WaOff, "Sesi WhatsApp sedang dipakai proses backend lain")
			time.Sleep(15 * time.Second)
		}
		for {
			err := g.open(cfg, main)
			if err == nil {
				return
			}
			log.Printf("[WA] gagal menyiapkan gateway: %v", err)
			g.fail(WaOff, "Gateway WhatsApp gagal disiapkan, dicoba lagi otomatis")
			time.Sleep(time.Minute)
		}
	}()
}

func (g *waGateway) acquireLock(main *sql.DB) bool {
	ctx := context.Background()
	conn, err := main.Conn(ctx)
	if err != nil {
		return false
	}
	var ok bool
	if err := conn.QueryRowContext(ctx, "SELECT pg_try_advisory_lock($1)", waLockKey).Scan(&ok); err != nil || !ok {
		conn.Close()
		return false
	}
	g.lock = conn // disimpan terbuka selama proses hidup
	return true
}

func dsnValue(v string) string {
	return "'" + strings.NewReplacer(`\`, `\\`, `'`, `\'`).Replace(v) + "'"
}

func (g *waGateway) open(cfg *config.Config, main *sql.DB) error {
	ctx := context.Background()
	if _, err := main.ExecContext(ctx, "CREATE SCHEMA IF NOT EXISTS "+waSchema); err != nil {
		return err
	}
	dsn := fmt.Sprintf("host=%s user=%s password=%s dbname=%s port=%s sslmode=%s search_path=%s",
		dsnValue(cfg.DBHost), dsnValue(cfg.DBUser), dsnValue(cfg.DBPassword), dsnValue(cfg.DBName), dsnValue(cfg.DBPort), dsnValue(cfg.DBSSLMode), waSchema)
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(5)
	c := sqlstore.NewWithDB(db, "postgres", waLogger{"db"})
	if err := c.Upgrade(ctx); err != nil {
		db.Close()
		return err
	}
	store.SetOSInfo("ERP Berkat Jaya", [3]uint32{1, 0, 0})
	dev, err := c.GetFirstDevice(ctx)
	if err != nil {
		db.Close()
		return err
	}
	g.mu.Lock()
	g.container, g.started = c, true
	g.mu.Unlock()
	if dev.ID == nil {
		g.set(WaUnlinked, "")
		return nil
	}
	cl := g.newClient(dev)
	g.mu.Lock()
	g.client = cl
	g.mu.Unlock()
	cl.InitialAutoReconnect = true
	if err := cl.Connect(); err != nil {
		g.fail(WaConnecting, "Belum bisa menyambung ke WhatsApp, dicoba lagi otomatis")
		log.Printf("[WA] connect: %v", err)
	}
	return nil
}

func (g *waGateway) newClient(dev *store.Device) *whatsmeow.Client {
	cl := whatsmeow.NewClient(dev, waLogger{"client"})
	cl.EnableAutoReconnect = true
	cl.ManualHistorySyncDownload = true // riwayat chat HP tidak diunduh
	cl.AddEventHandler(func(evt any) { g.handle(cl, evt) })
	return cl
}

func (g *waGateway) isCurrent(cl *whatsmeow.Client) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.client == cl
}

func (g *waGateway) handle(cl *whatsmeow.Client, evt any) {
	if !g.isCurrent(cl) {
		return
	}
	switch e := evt.(type) {
	case *events.Connected:
		g.set(WaConnected, "")
	case *events.Disconnected:
		g.fail(WaConnecting, "Sambungan terputus, menyambung ulang otomatis")
	case *events.LoggedOut:
		g.mu.Lock()
		g.client = nil
		g.mu.Unlock()
		g.fail(WaUnlinked, "Tautan diputus dari HP atau oleh WhatsApp. Scan QR ulang.")
		g.problem("Tautan WhatsApp terputus. Scan QR ulang di menu Persetujuan & WhatsApp.")
	case *events.StreamReplaced:
		g.fail(WaConnecting, "Sesi dipakai di tempat lain, menyambung ulang otomatis")
		g.reconnect(cl, 30*time.Second)
	case *events.TemporaryBan:
		g.fail(WaConnecting, "Nomor dibatasi sementara oleh WhatsApp: "+e.String())
		g.problem("Nomor WhatsApp dibatasi sementara oleh WhatsApp. Hentikan pengiriman dokumen dulu.")
		g.reconnect(cl, max(e.Expire, time.Minute))
	case *events.ClientOutdated:
		g.fail(WaUnlinked, "Versi gateway sudah lama. Perbarui aplikasi ERP.")
		g.problem("Gateway WhatsApp perlu diperbarui.")
	case *events.Receipt:
		if g.OnReceipt == nil || e.IsFromMe {
			return
		}
		ids := make([]string, 0, len(e.MessageIDs))
		for _, id := range e.MessageIDs {
			ids = append(ids, string(id))
		}
		switch e.Type {
		case types.ReceiptTypeDelivered:
			go g.OnReceipt(ids, false)
		case types.ReceiptTypeRead, types.ReceiptTypeReadSelf:
			go g.OnReceipt(ids, true)
		}
	}
}

func (g *waGateway) reconnect(cl *whatsmeow.Client, after time.Duration) {
	time.AfterFunc(after, func() {
		if g.isCurrent(cl) && !cl.IsConnected() {
			if err := cl.Connect(); err != nil {
				log.Printf("[WA] connect: %v", err)
				g.reconnect(cl, time.Minute)
			}
		}
	})
}

func (g *waGateway) problem(msg string) {
	log.Printf("[WA] %s", msg)
	if g.OnProblem != nil {
		go g.OnProblem(msg)
	}
}

func (g *waGateway) set(state, errMsg string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.state, g.lastErr = state, errMsg
	if state != WaPairing {
		g.qr = ""
	}
}

func (g *waGateway) fail(state, msg string) { g.set(state, msg) }

func (g *waGateway) Status() WaStatus {
	g.mu.Lock()
	defer g.mu.Unlock()
	s := WaStatus{State: g.state, Error: g.lastErr, QR: g.qr}
	if g.client != nil && g.client.Store.ID != nil {
		s.Phone, s.Name = g.client.Store.ID.User, g.client.Store.PushName
	}
	return s
}

func (g *waGateway) Connected() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.client != nil && g.state == WaConnected && g.client.IsLoggedIn()
}

// Pair memulai tautan baru. Kode QR terbaru dibaca lewat Status().
func (g *waGateway) Pair() error {
	g.mu.Lock()
	if !g.started {
		g.mu.Unlock()
		return errors.New("Gateway WhatsApp belum siap. Coba lagi sebentar.")
	}
	if g.client != nil && g.client.Store.ID != nil {
		g.mu.Unlock()
		return errors.New("Nomor sudah tertaut. Putuskan dulu bila ingin mengganti nomor.")
	}
	if g.state == WaPairing {
		g.mu.Unlock()
		return nil
	}
	if g.client != nil {
		go g.client.Disconnect()
	}
	ctx, cancel := context.WithTimeout(context.Background(), waPairingLimit)
	cl := g.newClient(g.container.NewDevice())
	g.client, g.pairStop = cl, cancel
	g.state, g.lastErr, g.qr = WaPairing, "", ""
	g.mu.Unlock()

	ch, err := cl.GetQRChannel(ctx)
	if err == nil {
		err = cl.Connect()
	}
	if err != nil {
		cancel()
		log.Printf("[WA] pairing: %v", err)
		g.dropPairing(cl, "Tidak bisa menghubungi WhatsApp. Periksa internet server.")
		return errors.New("Tidak bisa menghubungi WhatsApp. Periksa internet server.")
	}
	go func() {
		defer cancel()
		for it := range ch {
			switch it.Event {
			case whatsmeow.QRChannelEventCode:
				g.mu.Lock()
				if g.client == cl && g.state == WaPairing {
					g.qr = it.Code
				}
				g.mu.Unlock()
			case "success":
				g.mu.Lock()
				if g.client == cl {
					g.qr = ""
					if g.state == WaPairing {
						g.state = WaConnecting
					}
				}
				g.mu.Unlock()
				return
			default:
				g.dropPairing(cl, "QR tidak di-scan tepat waktu atau ditolak. Coba lagi.")
				return
			}
		}
		if cl.Store.ID == nil {
			g.dropPairing(cl, "QR tidak di-scan tepat waktu. Coba lagi.")
		}
	}()
	return nil
}

func (g *waGateway) dropPairing(cl *whatsmeow.Client, msg string) {
	cl.Disconnect()
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.client == cl {
		g.client, g.state, g.qr, g.lastErr = nil, WaUnlinked, "", msg
	}
}

// Unlink memutus tautan (juga hilang dari daftar Perangkat Tertaut di HP) dan menghapus kunci sesi.
func (g *waGateway) Unlink() error {
	g.mu.Lock()
	cl, stop := g.client, g.pairStop
	g.mu.Unlock()
	if cl == nil {
		return errors.New("Belum ada nomor yang tertaut")
	}
	if stop != nil {
		stop()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if cl.Store.ID != nil {
		if err := cl.Logout(ctx); err != nil {
			// WhatsApp tidak terjangkau: kunci tetap dihapus di sini, tautannya dihapus manual di HP
			log.Printf("[WA] logout: %v", err)
			if err := cl.Store.Delete(ctx); err != nil {
				return errors.New("Gagal menghapus sesi WhatsApp")
			}
		}
	}
	g.dropPairing(cl, "")
	return nil
}

var nonDigit = regexp.MustCompile(`\D`)

// NormalizePhone: 0812..., +62 812..., 62812... → 62812.... Kosong = bukan nomor HP yang wajar.
func NormalizePhone(p string) string {
	plus := strings.HasPrefix(strings.TrimSpace(p), "+")
	d := nonDigit.ReplaceAllString(p, "")
	switch {
	case strings.HasPrefix(d, "620"):
		d = "62" + d[3:]
	case strings.HasPrefix(d, "0"):
		d = "62" + d[1:]
	case strings.HasPrefix(d, "8") && !plus:
		d = "62" + d
	}
	if len(d) < 10 || len(d) > 15 {
		return ""
	}
	if strings.HasPrefix(d, "62") && !strings.HasPrefix(d, "628") {
		return "" // telepon rumah / kantor
	}
	return d
}

func (g *waGateway) target(ctx context.Context, phone string) (*whatsmeow.Client, types.JID, error) {
	if !g.Connected() {
		return nil, types.JID{}, ErrWaNotConnected
	}
	g.mu.Lock()
	cl := g.client
	g.mu.Unlock()
	if cl == nil {
		return nil, types.JID{}, ErrWaNotConnected
	}
	n := NormalizePhone(phone)
	if n == "" {
		return nil, types.JID{}, errors.New("Nomor WhatsApp tidak valid")
	}
	res, err := cl.IsOnWhatsApp(ctx, []string{"+" + n})
	if err != nil {
		return nil, types.JID{}, fmt.Errorf("gagal memeriksa nomor: %w", err)
	}
	if len(res) == 0 || !res[0].IsIn {
		return nil, types.JID{}, errors.New("Nomor " + n + " tidak terdaftar di WhatsApp")
	}
	return cl, res[0].JID, nil
}

func (g *waGateway) SendText(ctx context.Context, phone, text string) (string, error) {
	cl, to, err := g.target(ctx, phone)
	if err != nil {
		return "", err
	}
	r, err := cl.SendMessage(ctx, to, &waE2E.Message{Conversation: proto.String(text)})
	return string(r.ID), err
}

func (g *waGateway) SendPDF(ctx context.Context, phone, caption, fileName string, pdf []byte) (string, error) {
	cl, to, err := g.target(ctx, phone)
	if err != nil {
		return "", err
	}
	up, err := cl.Upload(ctx, pdf, whatsmeow.MediaDocument)
	if err != nil {
		return "", fmt.Errorf("gagal mengunggah dokumen: %w", err)
	}
	r, err := cl.SendMessage(ctx, to, &waE2E.Message{DocumentMessage: &waE2E.DocumentMessage{
		URL: &up.URL, DirectPath: &up.DirectPath, MediaKey: up.MediaKey, FileEncSHA256: up.FileEncSHA256, FileSHA256: up.FileSHA256, FileLength: &up.FileLength,
		Mimetype: proto.String("application/pdf"), FileName: proto.String(fileName), Title: proto.String(fileName), Caption: proto.String(caption),
	}})
	return string(r.ID), err
}
