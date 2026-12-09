package handlers

import (
	"fmt"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// =====================================================================================
// Cetak Faktur oleh Checker (wajib sebelum Pengiriman)
//
//  1. Checker "Setuju Semua" → nota MENUNGGU_CETAK (stok & jurnal sudah dibukukan).
//  2. Checker tekan Cetak Faktur di HP → job ANTRI → PC "Stasiun Cetak" (halaman web) mencetak otomatis
//     → job DICETAK, faktur tercatat "dicetak jam .. oleh Checker ..".
//  3. Checker scan barcode di kertas faktur → Kirim ke Pengiriman (SIAP_KIRIM).
//  4. Pengiriman wajib scan barcode faktur fisik sebelum Kirim.
//  Lupa cetak → peringatan merah di HP checker + notif Admin. Cetak ulang hanya Admin (SALINAN).
// =====================================================================================

// printStations: PC Stasiun Cetak yang aktif (heartbeat dari polling halaman stasiun).
var printStations = &stationRegistry{seen: map[uuid.UUID]map[string]time.Time{}}

type stationRegistry struct {
	mu   sync.Mutex
	seen map[uuid.UUID]map[string]time.Time
}

func (r *stationRegistry) beat(companyID uuid.UUID, name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.seen[companyID] == nil {
		r.seen[companyID] = map[string]time.Time{}
	}
	r.seen[companyID][name] = time.Now()
}

// online: ada stasiun yang melapor dalam 30 detik terakhir.
func (r *stationRegistry) online(companyID uuid.UUID) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, t := range r.seen[companyID] {
		if time.Since(t) < 30*time.Second {
			return true
		}
	}
	return false
}

func (r *stationRegistry) list(companyID uuid.UUID) []gin.H {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []gin.H{}
	for n, t := range r.seen[companyID] {
		if time.Since(t) < 30*time.Second {
			out = append(out, gin.H{"name": n, "last_seen": t})
		}
	}
	return out
}

// ffUnprintedTask: nota yang sudah lulus cek oleh checker ini tetapi faktur belum dicetak & belum diminta cetak.
func ffUnprintedTask(companyID, userID uuid.UUID) (uuid.UUID, string) {
	var row struct {
		ID        uuid.UUID
		InvoiceNo string
	}
	database.DB.Raw(`SELECT s.id, s.invoice_no FROM sales s
		WHERE s.company_id = ? AND s.deleted_at IS NULL AND s.checker_id = ? AND s.fulfillment_status = ?
		AND COALESCE(s.is_printed, false) = false
		AND NOT EXISTS (SELECT 1 FROM faktur_print_jobs j WHERE j.sale_id = s.id AND j.deleted_at IS NULL AND j.status IN ('ANTRI', 'PROSES'))
		ORDER BY s.checked_at LIMIT 1`, companyID, userID, ffWaitPrint).Scan(&row)
	return row.ID, row.InvoiceNo
}

func canHandlePrintedSale(c *gin.Context, sale *models.Sale, userID uuid.UUID) bool {
	if isFulfillmentAdmin(c) {
		return true
	}
	return isUserChecker(c) && sale.CheckerID != nil && *sale.CheckerID == userID
}

// POST /fulfillment/:id/print — Checker menekan Cetak Faktur. Faktur dikirim ke antrean Stasiun Cetak.
func (h *SalesHandler) RequestFakturPrint(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var sale models.Sale
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&sale).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Nota tidak ditemukan", nil)
		return
	}
	if !canHandlePrintedSale(c, &sale, userID) {
		utils.SendError(c, http.StatusForbidden, "Faktur dicetak oleh checker yang mengecek nota ini", nil)
		return
	}
	if ffCheckerAckPending(sale.ID) > 0 {
		utils.SendError(c, http.StatusConflict, "Ada item yang DIBATALKAN. Keluarkan dari paket lalu tekan KONFIRMASI dulu.", nil)
		return
	}
	// SIAP_KIRIM yang belum dicetak: nota lulus cek sebelum aturan wajib cetak; tetap boleh dicetak checker-nya
	st := strings.ToUpper(sale.Status)
	readyUnshipped := sale.FulfillmentStatus == ffReady && st != "DIKIRIM" && st != "SELESAI" && st != "DITERIMA" && st != "CANCELLED"
	if sale.FulfillmentStatus != ffWaitPrint && !readyUnshipped {
		utils.SendError(c, http.StatusBadRequest, "Faktur hanya dicetak setelah lulus cek (status: "+sale.FulfillmentStatus+")", nil)
		return
	}
	if sale.IsPrinted {
		utils.SendError(c, http.StatusConflict, "Faktur sudah dicetak. Bila faktur rusak/hilang, cetak ulang (SALINAN) oleh Admin.", nil)
		return
	}
	var job models.FakturPrintJob
	if database.DB.Where("sale_id = ? AND status IN ('ANTRI', 'PROSES')", sale.ID).Order("created_at DESC").Limit(1).Find(&job).RowsAffected > 0 {
		utils.SendSuccess(c, "Faktur sudah dalam antrean cetak", gin.H{"job": job, "station_online": printStations.online(companyID)})
		return
	}
	job = models.FakturPrintJob{
		CompanyID: companyID, SaleID: sale.ID, InvoiceNo: sale.InvoiceNo, Kind: "ASLI", Status: "ANTRI",
		RequestedBy: userID, RequestedByName: ffUserName(userID),
	}
	if err := database.DB.Create(&job).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat antrean cetak", err.Error())
		return
	}
	ffLog(database.DB, companyID, sale.ID, nil, "CHECK", "PRINT_REQUEST", "", "", 0, "Cetak faktur diminta "+job.RequestedByName, userID)
	online := printStations.online(companyID)
	msg := "Faktur dikirim ke Stasiun Cetak"
	if !online {
		msg = "Faktur masuk antrean, tetapi Stasiun Cetak sedang tidak aktif. Minta Admin membuka halaman Stasiun Cetak di PC."
		pushFulfillmentWeb(sale.ID, "station_offline", "Checker "+job.RequestedByName+" menunggu cetak faktur.")
	}
	utils.SendSuccess(c, msg, gin.H{"job": job, "station_online": online})
}

// GET /fulfillment/print-jobs?station=PC-1 — dipanggil berkala oleh halaman Stasiun Cetak (sekaligus heartbeat).
func (h *SalesHandler) ListPrintJobs(c *gin.Context) {
	if !isFulfillmentAdmin(c) && !isUserGudang(c) && !isUserChecker(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	if st := strings.TrimSpace(c.Query("station")); st != "" {
		printStations.beat(companyID, st)
	}
	var pending, recent []models.FakturPrintJob
	database.DB.Where("company_id = ? AND status = 'ANTRI'", companyID).Order("created_at").Find(&pending)
	database.DB.Where("company_id = ? AND status <> 'ANTRI' AND created_at > ?", companyID, time.Now().Add(-24*time.Hour)).
		Order("created_at DESC").Limit(40).Find(&recent)
	if pending == nil {
		pending = []models.FakturPrintJob{}
	}
	if recent == nil {
		recent = []models.FakturPrintJob{}
	}
	utils.SendSuccess(c, "OK", gin.H{"pending": pending, "recent": recent, "stations": printStations.list(companyID)})
}

// POST /fulfillment/print-jobs/:jid/claim {station} — stasiun mengunci job sebelum mencetak (cegah cetak ganda).
func (h *SalesHandler) ClaimPrintJob(c *gin.Context) {
	if !isFulfillmentAdmin(c) && !isUserGudang(c) && !isUserChecker(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	jid, err := uuid.Parse(c.Param("jid"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var req struct {
		Station string `json:"station"`
	}
	_ = c.ShouldBindJSON(&req)
	station := strings.TrimSpace(req.Station)
	if station == "" {
		station = "Stasiun Cetak"
	}
	now := time.Now()
	res := database.DB.Model(&models.FakturPrintJob{}).Where("id = ? AND company_id = ? AND status = 'ANTRI'", jid, companyID).
		Updates(map[string]interface{}{"status": "PROSES", "station_name": station, "claimed_at": now})
	if res.RowsAffected == 0 {
		utils.SendError(c, http.StatusConflict, "Job sudah diambil stasiun lain", nil)
		return
	}
	printStations.beat(companyID, station)
	var job models.FakturPrintJob
	database.DB.First(&job, "id = ?", jid)
	utils.SendSuccess(c, "OK", job)
}

// POST /fulfillment/print-jobs/:jid/done {ok, error} — stasiun melapor hasil cetak.
func (h *SalesHandler) FinishPrintJob(c *gin.Context) {
	if !isFulfillmentAdmin(c) && !isUserGudang(c) && !isUserChecker(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	jid, err := uuid.Parse(c.Param("jid"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var req struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	_ = c.ShouldBindJSON(&req)
	var job models.FakturPrintJob
	if err := database.DB.Where("id = ? AND company_id = ? AND status = 'PROSES'", jid, companyID).First(&job).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Job tidak ditemukan / sudah selesai", nil)
		return
	}
	now := time.Now()
	if !req.OK {
		msg := strings.TrimSpace(req.Error)
		if msg == "" {
			msg = "Stasiun gagal mencetak"
		}
		database.DB.Model(&job).Updates(map[string]interface{}{"status": "GAGAL", "error": msg})
		pushFulfillment(job.SaleID, "print_failed", uuid.Nil, "Cetak faktur "+job.InvoiceNo+" GAGAL\n"+msg+". Tekan Cetak Faktur lagi.", job.RequestedBy)
		utils.SendSuccess(c, "Dicatat gagal", nil)
		return
	}
	tx := database.DB.Begin()
	tx.Model(&job).Updates(map[string]interface{}{"status": "DICETAK", "printed_at": now})
	tx.Exec(`UPDATE sales SET is_printed = true, print_count = COALESCE(print_count, 0) + 1, printed_at = ?, printed_by = ?, updated_at = ?
		WHERE id = ?`, now, job.RequestedBy, now, job.SaleID)
	// Faktur tercetak = nota langsung masuk menu Pengiriman (bukti fisik dicek lewat scan wajib di Pengiriman)
	tx.Exec("UPDATE sales SET fulfillment_status = ? WHERE id = ? AND fulfillment_status = ?", ffReady, job.SaleID, ffWaitPrint)
	note := fmt.Sprintf("Faktur dicetak %s oleh %s di %s, masuk Pengiriman", now.Format("15:04"), job.RequestedByName, job.StationName)
	ffLog(tx, companyID, job.SaleID, nil, "CHECK", "PRINTED", "", "", 0, note, job.RequestedBy)
	if err := tx.Commit().Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan", err.Error())
		return
	}
	pushFulfillment(job.SaleID, "printed", uuid.Nil, "Faktur "+job.InvoiceNo+" sudah dicetak\nAmbil faktur di "+job.StationName+" dan sertakan di paket. Nota sudah masuk Pengiriman.", job.RequestedBy)
	pushFulfillmentWeb(job.SaleID, "ready_to_ship", note)
	utils.SendSuccess(c, note, nil)
}

// POST /fulfillment/:id/handover {barcode} — checker scan barcode di faktur fisik → nota masuk menu Pengiriman.
func (h *SalesHandler) HandoverFulfillment(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var req struct {
		Barcode string `json:"barcode"`
	}
	_ = c.ShouldBindJSON(&req)
	var sale models.Sale
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&sale).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Nota tidak ditemukan", nil)
		return
	}
	if !canHandlePrintedSale(c, &sale, userID) {
		utils.SendError(c, http.StatusForbidden, "Hanya checker nota ini yang menyerahkan ke Pengiriman", nil)
		return
	}
	if sale.FulfillmentStatus != ffWaitPrint {
		utils.SendError(c, http.StatusBadRequest, "Nota tidak menunggu serah ke Pengiriman (status: "+sale.FulfillmentStatus+")", nil)
		return
	}
	if !sale.IsPrinted {
		utils.SendError(c, http.StatusBadRequest, "Faktur Belum Dicetak. Tekan Cetak Faktur dulu.", nil)
		return
	}
	code := normalizeInvoiceBarcode(req.Barcode)
	if code == "" {
		utils.SendError(c, http.StatusBadRequest, "Scan barcode di kertas faktur", nil)
		return
	}
	if code != normalizeInvoiceBarcode(sale.InvoiceNo) {
		utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Barcode %s bukan faktur %s. Scan faktur yang benar.", strings.TrimSpace(req.Barcode), sale.InvoiceNo), nil)
		return
	}
	now := time.Now()
	database.DB.Model(&models.Sale{}).Where("id = ? AND fulfillment_status = ?", sale.ID, ffWaitPrint).
		Updates(map[string]interface{}{"fulfillment_status": ffReady, "updated_by": userID})
	ffLog(database.DB, companyID, sale.ID, nil, "CHECK", "HANDOVER", "", "", 0,
		fmt.Sprintf("Faktur fisik discan %s jam %s, masuk Pengiriman", ffUserName(userID), now.Format("15:04")), userID)
	pushFulfillmentWeb(sale.ID, "ready_to_ship", "")
	out, _, _ := loadFulfillmentDetail(database.DB, companyID, id, false)
	utils.SendSuccess(c, "Faktur "+sale.InvoiceNo+" masuk menu Pengiriman", out)
}

// normalizeInvoiceBarcode: hasil scan dibandingkan tanpa beda huruf besar/kecil & spasi.
func normalizeInvoiceBarcode(s string) string {
	return strings.ToUpper(strings.Join(strings.Fields(s), ""))
}

// ffLogItemEdits: bandingkan item sebelum & sesudah Admin menyimpan form Ubah, catat tiap perbedaan
// (EDIT_ITEM) supaya otomatis tercetak di KETERANGAN REVISI faktur.
func ffLogItemEdits(tx *gorm.DB, companyID, saleID uuid.UUID, before, after []models.SaleItem, userID uuid.UUID) {
	for _, e := range diffSaleItems(before, after) {
		var name, unit string
		tx.Raw("SELECT name FROM products WHERE id = ?", e.ProductID).Scan(&name)
		tx.Raw("SELECT name FROM units WHERE id = ?", e.UnitID).Scan(&unit)
		var note string
		switch {
		case e.OldQty <= qtyEps:
			note = fmt.Sprintf("%g %s DITAMBAHKAN", e.NewQty, unit)
		case e.NewQty <= qtyEps:
			note = fmt.Sprintf("%g %s DIHAPUS", e.OldQty, unit)
		default:
			var parts []string
			if math.Abs(e.OldQty-e.NewQty) > qtyEps {
				parts = append(parts, fmt.Sprintf("qty %g → %g %s", e.OldQty, e.NewQty, unit))
			}
			if math.Abs(e.OldNet-e.NewNet) > 0.01 {
				parts = append(parts, fmt.Sprintf("harga setelah diskon %.0f → %.0f", e.OldNet, e.NewNet))
			}
			note = strings.Join(parts, ", ")
		}
		ffLog(tx, companyID, saleID, nil, "ADMIN", "EDIT_ITEM", name, "", e.NewQty, note, userID)
	}
}

type saleItemEdit struct {
	ProductID, UnitID uuid.UUID
	OldQty, NewQty    float64
	OldNet, NewNet    float64 // harga per satuan setelah diskon item
}

// diffSaleItems menjumlah per produk+satuan (satu produk bisa beberapa baris batch), hanya mengembalikan yang berubah.
func diffSaleItems(before, after []models.SaleItem) []saleItemEdit {
	type key struct{ p, u uuid.UUID }
	idx := map[key]int{}
	var rows []saleItemEdit
	add := func(items []models.SaleItem, isNew bool) {
		for _, it := range items {
			k := key{it.ProductID, it.UnitID}
			i, ok := idx[k]
			if !ok {
				i = len(rows)
				idx[k] = i
				rows = append(rows, saleItemEdit{ProductID: it.ProductID, UnitID: it.UnitID})
			}
			total := it.Qty*it.UnitPrice - it.Discount
			if isNew {
				rows[i].NewQty += it.Qty
				rows[i].NewNet += total
			} else {
				rows[i].OldQty += it.Qty
				rows[i].OldNet += total
			}
		}
	}
	add(before, false)
	add(after, true)
	var out []saleItemEdit
	for _, r := range rows {
		if r.OldQty > qtyEps {
			r.OldNet /= r.OldQty
		}
		if r.NewQty > qtyEps {
			r.NewNet /= r.NewQty
		}
		if math.Abs(r.OldQty-r.NewQty) > qtyEps || math.Abs(r.OldNet-r.NewNet) > 0.01 {
			out = append(out, r)
		}
	}
	return out
}

// ffRevisedSales: nota yang punya keterangan revisi. Sumbernya harus sama dengan ffRevisionNotes.
func ffRevisedSales(companyID uuid.UUID) map[uuid.UUID]bool {
	var ids []uuid.UUID
	database.DB.Raw(`SELECT x.sale_id FROM sale_item_cancels x JOIN sales s ON s.id = x.sale_id
			WHERE x.company_id = ? AND x.deleted_at IS NULL AND (s.reactivated_at IS NULL OR x.created_at > s.reactivated_at)
		UNION SELECT l.sale_id FROM fulfillment_logs l JOIN sales s ON s.id = l.sale_id
			WHERE l.company_id = ? AND l.deleted_at IS NULL AND (s.reactivated_at IS NULL OR l.created_at > s.reactivated_at)
			AND l.action IN ('REVISE_QTY', 'EDIT_ITEM', 'REJECT_ITEM')`, companyID, companyID).Scan(&ids)
	out := make(map[uuid.UUID]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out
}

// ffRevisionNotes: keterangan revisi otomatis yang tercetak di faktur (item dibatalkan, qty diubah Admin,
// item yang ditolak checker lalu diperbaiki).
// Revisi sebelum faktur batal diaktifkan kembali tidak ikut tercetak.
func ffRevisionNotes(saleID uuid.UUID) []string {
	var notes []string
	var since time.Time
	var sale models.Sale
	if database.DB.Select("id, reactivated_at").Limit(1).Find(&sale, "id = ?", saleID); sale.ReactivatedAt != nil {
		since = *sale.ReactivatedAt
	}
	var cancels []models.SaleItemCancel
	database.DB.Where("sale_id = ? AND created_at > ?", saleID, since).Order("created_at").Find(&cancels)
	for _, x := range cancels {
		n := fmt.Sprintf("%s %g %s DIBATALKAN", x.ProductName, x.Qty, x.UnitName)
		if strings.TrimSpace(x.Reason) != "" {
			n += " (" + strings.TrimSpace(x.Reason) + ")"
		}
		notes = append(notes, n)
	}
	var logs []models.FulfillmentLog
	database.DB.Where("sale_id = ? AND created_at > ? AND action IN ('REVISE_QTY', 'EDIT_ITEM', 'REJECT_ITEM')", saleID, since).Order("created_at").Find(&logs)
	rejected := map[string]bool{}
	for _, l := range logs {
		switch l.Action {
		case "REVISE_QTY", "EDIT_ITEM":
			notes = append(notes, fmt.Sprintf("%s %s", l.ProductName, l.Note))
		case "REJECT_ITEM":
			if !rejected[l.ProductName] {
				rejected[l.ProductName] = true
				notes = append(notes, l.ProductName+" diperbaiki setelah dicek ulang")
			}
		}
	}
	return notes
}

// ffPrintWatch (dipanggil watcher tiap 15 detik):
// - lulus cek tapi faktur belum dicetak > batas menit → peringatan merah ke checker + notif Admin;
// - job antre > 60 detik tanpa stasiun aktif → notif Admin;
// - job PROSES > 3 menit tanpa laporan → GAGAL, checker diminta cetak lagi.
func ffPrintWatch(now time.Time) {
	var unprinted []struct {
		ID        uuid.UUID
		CompanyID uuid.UUID
		InvoiceNo string
		CheckerID *uuid.UUID
		Checker   string
		CheckedAt time.Time
	}
	database.DB.Raw(`SELECT id, company_id, invoice_no, checker_id, COALESCE(checker_name, '') AS checker, checked_at FROM sales
		WHERE deleted_at IS NULL AND fulfillment_status = ? AND COALESCE(is_printed, false) = false
		AND print_warn_notified_at IS NULL AND checked_at IS NOT NULL`, ffWaitPrint).Scan(&unprinted)
	for _, s := range unprinted {
		limit := ffSettingInt(s.CompanyID, ffKeyClaimWarn)
		if now.Sub(s.CheckedAt) < time.Duration(limit)*time.Minute {
			continue
		}
		database.DB.Model(&models.Sale{}).Where("id = ?", s.ID).Update("print_warn_notified_at", now)
		ffLog(database.DB, s.CompanyID, s.ID, nil, "CHECK", "PRINT_LATE", "", "", 0, fmt.Sprintf("Sudah dicek tapi faktur belum dicetak lebih dari %d menit", limit), uuid.Nil)
		pushFulfillmentWeb(s.ID, "print_pending", fmt.Sprintf("Sudah dicek %s tapi faktur belum dicetak (%d menit). Order tertahan, belum masuk Pengiriman.", s.Checker, limit))
		if s.CheckerID != nil {
			pushFulfillment(s.ID, "print_reminder", uuid.Nil, "⚠ Faktur Belum Dicetak — "+s.InvoiceNo+"\nOrder tertahan dan tidak masuk Pengiriman. Tekan Cetak Faktur sekarang.", *s.CheckerID)
		}
	}

	var jobs []models.FakturPrintJob
	database.DB.Where("status = 'ANTRI' AND warned_at IS NULL AND created_at < ?", now.Add(-60*time.Second)).Find(&jobs)
	for _, j := range jobs {
		if printStations.online(j.CompanyID) {
			continue
		}
		database.DB.Model(&j).Update("warned_at", now)
		pushFulfillmentWeb(j.SaleID, "station_offline", "Faktur menunggu dicetak lebih dari 1 menit. Buka halaman Stasiun Cetak di PC area cek.")
	}

	var stuck []models.FakturPrintJob
	database.DB.Where("status = 'PROSES' AND claimed_at < ?", now.Add(-3*time.Minute)).Find(&stuck)
	for _, j := range stuck {
		database.DB.Model(&j).Updates(map[string]interface{}{"status": "GAGAL", "error": "Stasiun tidak melapor selesai mencetak"})
		pushFulfillment(j.SaleID, "print_failed", uuid.Nil, "Cetak faktur "+j.InvoiceNo+" tidak terkonfirmasi\nPeriksa printer, lalu tekan Cetak Faktur lagi.", j.RequestedBy)
	}
}
