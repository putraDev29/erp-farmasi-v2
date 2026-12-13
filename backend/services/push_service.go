package services

// Notifikasi realtime untuk HP picker & checker:
//   - WebSocket: langsung memperbarui antrian saat aplikasi terbuka (tanpa Firebase).
//   - FCM HTTP v1: notifikasi sistem saat aplikasi di latar belakang / tertutup.
//
// FCM aktif bila file service account Firebase ada di FIREBASE_CREDENTIALS
// (default: secrets/firebase-service-account.json). File itu RAHASIA: jangan di-commit.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

// ==========================================
// WebSocket hub
// ==========================================

type wsClient struct {
	conn      *websocket.Conn
	send      chan []byte
	companyID uuid.UUID
	web       bool // tab browser web ERP (bukan HP)
	userID    uuid.UUID
	sales     bool // akun sales: kabar unit usaha disaring SalesWebFilter
}

// SalesWebFilter: kabar ini boleh diterima akun sales tersebut (hanya data sendiri / tim). Diisi paket handlers.
var SalesWebFilter func(userID, companyID uuid.UUID, payload interface{}) bool

type realtimeHub struct {
	mu      sync.RWMutex
	clients map[uuid.UUID]map[*wsClient]bool
}

var Realtime = &realtimeHub{clients: map[uuid.UUID]map[*wsClient]bool{}}

// Serve menjalankan koneksi WebSocket milik userID sampai terputus.
// web=true untuk tab web ERP (menerima kabar aktivitas picking per unit usaha).
func (h *realtimeHub) Serve(conn *websocket.Conn, userID, companyID uuid.UUID, web, sales bool) {
	cl := &wsClient{conn: conn, send: make(chan []byte, 32), companyID: companyID, web: web, userID: userID, sales: sales}
	h.mu.Lock()
	if h.clients[userID] == nil {
		h.clients[userID] = map[*wsClient]bool{}
	}
	h.clients[userID][cl] = true
	h.mu.Unlock()

	defer func() {
		h.mu.Lock()
		delete(h.clients[userID], cl)
		if len(h.clients[userID]) == 0 {
			delete(h.clients, userID)
		}
		h.mu.Unlock()
		conn.Close()
	}()

	// Penulis: pesan + ping tiap 30 detik agar koneksi tidak diputus proxy/NAT
	done := make(chan struct{})
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case msg := <-cl.send:
				conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
					conn.Close()
					return
				}
			case <-ticker.C:
				conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
				if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
					conn.Close()
					return
				}
			case <-done:
				return
			}
		}
	}()
	conn.SetReadLimit(4096)
	conn.SetReadDeadline(time.Now().Add(75 * time.Second))
	conn.SetPongHandler(func(string) error { return conn.SetReadDeadline(time.Now().Add(75 * time.Second)) })
	for {
		if _, _, err := conn.ReadMessage(); err != nil {
			break
		}
		conn.SetReadDeadline(time.Now().Add(75 * time.Second))
	}
	close(done)
}

// SendToUsers mengirim pesan JSON ke semua koneksi WebSocket user tersebut.
func (h *realtimeHub) SendToUsers(userIDs []uuid.UUID, payload interface{}) {
	msg, err := json.Marshal(payload)
	if err != nil {
		return
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	for _, id := range userIDs {
		for cl := range h.clients[id] {
			select {
			case cl.send <- msg:
			default: // klien lambat: lewati, antrian HP tetap dimuat ulang berkala
			}
		}
	}
}

// SendToCompanyWeb mengirim pesan ke semua tab web ERP yang sedang login di unit usaha tsb.
func (h *realtimeHub) SendToCompanyWeb(companyID uuid.UUID, payload interface{}) {
	msg, err := json.Marshal(payload)
	if err != nil {
		return
	}
	h.mu.RLock()
	var targets []*wsClient
	for _, set := range h.clients {
		for cl := range set {
			if cl.web && cl.companyID == companyID {
				targets = append(targets, cl)
			}
		}
	}
	h.mu.RUnlock()
	allow := map[uuid.UUID]bool{}
	for _, cl := range targets {
		if cl.sales {
			ok, done := allow[cl.userID]
			if !done {
				ok = SalesWebFilter != nil && SalesWebFilter(cl.userID, companyID, payload)
				allow[cl.userID] = ok
			}
			if !ok {
				continue
			}
		}
		select {
		case cl.send <- msg:
		default:
		}
	}
}

// ==========================================
// FCM HTTP v1
// ==========================================

type fcmCreds struct {
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

type fcmClient struct {
	mu        sync.Mutex
	loaded    bool
	creds     *fcmCreds
	token     string
	tokenExp  time.Time
	http      *http.Client
	warnedOff bool
}

var FCM = &fcmClient{http: &http.Client{Timeout: 15 * time.Second}}

func fcmCredentialsPath() string {
	if p := strings.TrimSpace(os.Getenv("FIREBASE_CREDENTIALS")); p != "" {
		return p
	}
	return "secrets/firebase-service-account.json"
}

// Enabled: true bila file service account tersedia & valid (dibaca sekali, dicoba ulang bila belum ada).
func (f *fcmClient) Enabled() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.loadLocked()
}

func (f *fcmClient) loadLocked() bool {
	if f.loaded {
		return true
	}
	raw, err := os.ReadFile(fcmCredentialsPath())
	if err != nil {
		if !f.warnedOff {
			log.Printf("[FCM] Nonaktif: file service account tidak ditemukan (%s). Notifikasi HP hanya lewat WebSocket.", fcmCredentialsPath())
			f.warnedOff = true
		}
		return false
	}
	var c fcmCreds
	if err := json.Unmarshal(raw, &c); err != nil || c.ProjectID == "" || c.ClientEmail == "" || c.PrivateKey == "" {
		log.Printf("[FCM] File service account tidak valid: %v", err)
		return false
	}
	if c.TokenURI == "" {
		c.TokenURI = "https://oauth2.googleapis.com/token"
	}
	f.creds, f.loaded = &c, true
	log.Printf("[FCM] Aktif untuk project %s", c.ProjectID)
	return true
}

// accessToken: OAuth2 JWT-bearer (service account) → access token, di-cache sampai 5 menit sebelum kedaluwarsa.
func (f *fcmClient) accessToken() (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.loadLocked() {
		return "", fmt.Errorf("FCM belum dikonfigurasi")
	}
	if f.token != "" && time.Now().Before(f.tokenExp.Add(-5*time.Minute)) {
		return f.token, nil
	}
	key, err := jwt.ParseRSAPrivateKeyFromPEM([]byte(f.creds.PrivateKey))
	if err != nil {
		return "", fmt.Errorf("private key service account tidak valid: %w", err)
	}
	now := time.Now()
	assertion, err := jwt.NewWithClaims(jwt.SigningMethodRS256, jwt.MapClaims{
		"iss":   f.creds.ClientEmail,
		"scope": "https://www.googleapis.com/auth/firebase.messaging",
		"aud":   f.creds.TokenURI,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	}).SignedString(key)
	if err != nil {
		return "", err
	}
	resp, err := f.http.PostForm(f.creds.TokenURI, url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"},
		"assertion":  {assertion},
	})
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var out struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
		Error       string `json:"error_description"`
	}
	json.NewDecoder(resp.Body).Decode(&out)
	if resp.StatusCode != 200 || out.AccessToken == "" {
		return "", fmt.Errorf("gagal mengambil access token FCM (%d): %s", resp.StatusCode, out.Error)
	}
	f.token, f.tokenExp = out.AccessToken, now.Add(time.Duration(out.ExpiresIn)*time.Second)
	return f.token, nil
}

// PushMessage: Title kosong = pesan data saja (mis. "nota sudah diambil" untuk menghapus notifikasi di HP lain).
type PushMessage struct {
	Title string
	Body  string
	Tag   string // notifikasi dengan tag sama saling menimpa (dipakai: id nota)
	Data  map[string]string
	// Channel Android: nota_masuk (default) atau nota_batal (pembatalan item, bunyi + getar kuat)
	Channel string
}

// Send mengirim ke tiap token. Mengembalikan token yang sudah tidak valid (untuk dihapus dari DB).
func (f *fcmClient) Send(tokens []string, m PushMessage) (invalid []string) {
	if len(tokens) == 0 || !f.Enabled() {
		return nil
	}
	at, err := f.accessToken()
	if err != nil {
		log.Printf("[FCM] %v", err)
		return nil
	}
	endpoint := fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send", f.creds.ProjectID)
	for _, t := range tokens {
		android := map[string]interface{}{"priority": "HIGH"}
		msg := map[string]interface{}{"token": t, "data": m.Data, "android": android}
		if m.Title != "" {
			msg["notification"] = map[string]string{"title": m.Title, "body": m.Body}
			ch := m.Channel
			if ch == "" {
				ch = "nota_masuk"
			}
			android["notification"] = map[string]interface{}{"channel_id": ch, "sound": "default", "tag": m.Tag, "default_vibrate_timings": true}
		}
		body, _ := json.Marshal(map[string]interface{}{"message": msg})
		req, _ := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+at)
		req.Header.Set("Content-Type", "application/json")
		resp, err := f.http.Do(req)
		if err != nil {
			log.Printf("[FCM] kirim gagal: %v", err)
			continue
		}
		rb, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode == 404 || (resp.StatusCode == 400 && strings.Contains(string(rb), "registration token")) ||
			strings.Contains(string(rb), "UNREGISTERED") {
			invalid = append(invalid, t)
		} else if resp.StatusCode >= 300 {
			log.Printf("[FCM] respon %d: %s", resp.StatusCode, strings.TrimSpace(string(rb)))
		}
	}
	return invalid
}
