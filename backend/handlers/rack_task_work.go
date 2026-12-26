package handlers

// Pengerjaan tugas isi ulang rak di HP: scan obat + jumlah dus (start) → scan item satu per satu (scan, divalidasi
// server tiap kali, progres tersimpan) → selesai (penuh atau sebagian). Stok baru berpindah saat selesai.
// Sisa item dari dus yang sudah dibuka dicatat per batch (open_box_remainders) dan muncul sebagai target tugas berikutnya.

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"sort"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type rackWork struct {
	task     models.RackTask
	prod     models.Product
	lay      *services.RackLayout
	from, to services.RackLayoutUnit
	perBox   float64               // item satuan tujuan per satu dus
	rem      map[string]float64    // batch → sisa item dari dus terbuka
	batches  []models.ProductBatch // batch obat di gudang ini (ED terdekat dulu)
	byBatch  map[string]models.ProductBatch
}

func rackErrResponse(c *gin.Context, err error, fallback string) {
	var re services.RackError
	var de docErr
	switch {
	case errors.As(err, &re):
		utils.SendError(c, http.StatusBadRequest, re.Error(), nil)
	case errors.As(err, &de):
		utils.SendError(c, http.StatusBadRequest, de.Error(), nil)
	default:
		utils.SendError(c, http.StatusInternalServerError, fallback, err.Error())
	}
}

// loadRackWork memuat tugas yang sedang dikerjakan user ini beserta susunan rak dan batch obatnya.
func loadRackWork(tx *gorm.DB, c *gin.Context, id uuid.UUID, lock bool) (*rackWork, error) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	w := &rackWork{}
	q := tx
	if lock {
		q = tx.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	if err := q.Where("id = ? AND company_id = ?", id, companyID).First(&w.task).Error; err != nil {
		return nil, services.RackError("Tugas tidak ditemukan")
	}
	if w.task.Status == models.RackTaskCancel {
		return nil, services.RackError("Tugas dibatalkan sistem: " + w.task.CancelNote)
	}
	if w.task.Status != models.RackTaskClaimed || w.task.ClaimedBy == nil || *w.task.ClaimedBy != userID {
		return nil, services.RackError("Tugas ini belum Anda ambil atau sedang dikerjakan petugas lain")
	}
	var inView int64
	tx.Model(&models.Warehouse{}).Where("id = ? AND id IN (?)", w.task.WarehouseID, viewWarehouseIDs(c)).Count(&inView)
	if inView == 0 {
		return nil, services.RackError("Gudang tugas ini di luar cabang yang Anda buka")
	}
	if err := tx.Select("id", "code", "name").First(&w.prod, "id = ?", w.task.ProductID).Error; err != nil {
		return nil, err
	}
	lay, err := services.LoadRackLayout(tx, w.task.WarehouseID, w.task.ProductID)
	if err != nil {
		return nil, err
	}
	w.lay = lay
	fi, ti := -1, -1
	for i, u := range lay.Units {
		switch u.UnitID {
		case w.task.FromUnitID:
			fi = i
		case w.task.ToUnitID:
			ti = i
		}
	}
	if fi < 0 || ti < 0 || lay.Units[fi].Mult <= 0 || w.task.FromQty <= 0 {
		return nil, services.RackError("Satuan tugas ini sudah berubah di master item. Kembalikan tugas lalu tunggu tugas baru")
	}
	w.from, w.to = lay.Units[fi], lay.Units[ti]
	w.perBox = w.task.ToQty / w.task.FromQty
	w.rem = map[string]float64{}
	for _, r := range lay.Remainders {
		if r.UnitID == w.to.UnitID {
			w.rem[r.BatchNumber] += r.Qty
		}
	}
	if err := tx.Where("warehouse_id = ? AND product_id = ?", w.task.WarehouseID, w.task.ProductID).
		Order("expired_date ASC, created_at ASC").Find(&w.batches).Error; err != nil {
		return nil, err
	}
	w.byBatch = map[string]models.ProductBatch{}
	for _, b := range w.batches {
		w.byBatch[b.BatchNumber] = b
	}
	return w, nil
}

// availBoxes: dus utuh yang masih bisa dibuka (di luar item yang sudah ada di dus terbuka).
func (w *rackWork) availBoxes() float64 {
	v := math.Floor((w.from.Qty+w.lay.Unplaced-w.to.Open*w.to.Mult)/w.from.Mult + 1e-6)
	return math.Max(v, 0)
}

func (w *rackWork) remTotal() float64 {
	t := 0.0
	for _, q := range w.rem {
		t += q
	}
	return t
}

func (w *rackWork) skips() map[string]string {
	m := map[string]string{}
	if strings.TrimSpace(w.task.Skips) != "" {
		json.Unmarshal([]byte(w.task.Skips), &m)
	}
	return m
}

type scanStat struct {
	perBatch map[string]int // item yang dihitung pindah: scan + input jumlah
	typed    map[string]int // dari scan, yang kodenya diketik
	input    map[string]int // item yang jumlahnya diinput tanpa scan (scan dus tetap wajib)
	box      map[string]int // label dus yang di-scan per batch
	total    int            // total item (scan + input)
	inputTot int
	boxTot   int
	lastAt   *time.Time
}

func loadScanStat(tx *gorm.DB, taskID uuid.UUID) (scanStat, error) {
	st := scanStat{perBatch: map[string]int{}, typed: map[string]int{}, input: map[string]int{}, box: map[string]int{}}
	var rows []models.RackTaskScan
	if err := tx.Where("task_id = ?", taskID).Order("created_at ASC").Find(&rows).Error; err != nil {
		return st, err
	}
	for _, r := range rows {
		t := r.CreatedAt
		st.lastAt = &t
		if r.Voided {
			continue
		}
		if r.Kind == "BOX" {
			st.box[r.BatchNumber]++
			st.boxTot++
			continue
		}
		q := r.Qty
		if q < 1 && r.Source != "INPUT" {
			q = 1
		}
		if q < 1 {
			continue
		}
		st.perBatch[r.BatchNumber] += q
		st.total += q
		switch r.Source {
		case "INPUT":
			st.input[r.BatchNumber] += q
			st.inputTot += q
		case "KETIK":
			st.typed[r.BatchNumber] += q
		}
	}
	return st, nil
}

// fefoCheck: aturan urutan buka dus. (1) sisa dus terbuka dihabiskan lebih dulu, (2) dus ber-ED lebih dekat wajib
// dibuka lebih dulu. Keduanya boleh dilewati bila fisiknya tidak ada (dilaporkan dengan alasan → tercatat override).
// Mengembalikan catatan override.
func (w *rackWork) fefoCheck(tx *gorm.DB, scanned map[string]int) ([]string, error) {
	skips := w.skips()
	res := services.AllocateOpenBoxes(w.perBox, w.rem, scanned)
	var opening []string
	for b, r := range res {
		if r.NewBoxes > 0 {
			opening = append(opening, b)
		}
	}
	sort.Strings(opening)
	var notes []string
	if len(opening) > 0 {
		rb := make([]string, 0, len(w.rem))
		for b := range w.rem {
			rb = append(rb, b)
		}
		sort.Strings(rb)
		for _, b := range rb {
			left := w.rem[b] - float64(scanned[b])
			if left <= 0.0001 {
				continue
			}
			if reason, ok := skips[strings.ToUpper(b)]; ok {
				notes = append(notes, fmt.Sprintf("sisa dus terbuka batch %s (%g item) dilewati: %s", b, left, reason))
			} else {
				return nil, services.RackError(fmt.Sprintf("Habiskan dulu sisa dus terbuka batch %s (%g item). Bila fisiknya tidak ada, laporkan \"tidak ada\" dengan alasan", b, left))
			}
		}
	}
	seen := map[string]bool{}
	var missing []string
	for _, c := range opening {
		exp := w.byBatch[c].ExpiredDate
		for _, e := range rackCandidates(tx, w.task.WarehouseID, w.task.ProductID, w.from.Mult, 50) {
			if !e.ExpiredDate.Before(exp) || strings.EqualFold(e.BatchNumber, c) || seen[e.BatchNumber] {
				continue
			}
			seen[e.BatchNumber] = true
			if r, ok := skips[strings.ToUpper(e.BatchNumber)]; ok {
				notes = append(notes, fmt.Sprintf("batch %s (ED %s) dilewati: %s", e.BatchNumber, e.ExpiredDate.Format("02/01/2006"), r))
			} else {
				missing = append(missing, fmt.Sprintf("%s (ED %s)", e.BatchNumber, e.ExpiredDate.Format("02/01/2006")))
			}
		}
	}
	if len(missing) > 0 {
		return nil, services.RackError("Buka dulu dus ber-ED lebih dekat: " + strings.Join(missing, ", ") + ". Bila fisiknya tidak ada, laporkan \"tidak ada\" dengan alasan")
	}
	return notes, nil
}

func (w *rackWork) openedBoxes(scanned map[string]int) int {
	n := 0
	for _, r := range services.AllocateOpenBoxes(w.perBox, w.rem, scanned) {
		n += r.NewBoxes
	}
	return n
}

// state: keadaan pengerjaan untuk layar HP.
func (w *rackWork) state(tx *gorm.DB) (gin.H, error) {
	st, err := loadScanStat(tx, w.task.ID)
	if err != nil {
		return nil, err
	}
	skips := w.skips()
	type bs struct {
		Batch     string     `json:"batch"`
		Expiry    *time.Time `json:"expired_date"`
		Scanned   int        `json:"scanned"`
		Input     int        `json:"input"`
		Boxes     int        `json:"box_scanned"`
		Remainder float64    `json:"remainder"`
	}
	names := map[string]bool{}
	for b := range w.rem {
		names[b] = true
	}
	for b := range st.box {
		names[b] = true
	}
	for b := range st.perBatch {
		names[b] = true
	}
	var batches []bs
	for b := range names {
		x := bs{Batch: b, Scanned: st.perBatch[b] - st.input[b], Input: st.input[b], Boxes: st.box[b], Remainder: w.rem[b]}
		if bb, ok := w.byBatch[b]; ok {
			e := bb.ExpiredDate
			x.Expiry = &e
		}
		batches = append(batches, x)
	}
	sort.Slice(batches, func(i, j int) bool {
		if batches[i].Expiry != nil && batches[j].Expiry != nil && !batches[i].Expiry.Equal(*batches[j].Expiry) {
			return batches[i].Expiry.Before(*batches[j].Expiry)
		}
		return batches[i].Batch < batches[j].Batch
	})
	// batch yang wajib dibuka lebih dulu: sisa dus terbuka, lalu ED terdekat yang tidak dilaporkan "tidak ada"
	reqBatch, reqReason := "", ""
	var reqExp *time.Time
	for _, r := range w.lay.Remainders {
		if r.UnitID == w.to.UnitID {
			if _, skip := skips[strings.ToUpper(r.BatchNumber)]; !skip {
				e := r.ExpiredDate
				reqBatch, reqExp, reqReason = r.BatchNumber, &e, "sisa dus terbuka"
				break
			}
		}
	}
	if reqBatch == "" {
		for _, e := range rackCandidates(tx, w.task.WarehouseID, w.task.ProductID, w.from.Mult, 20) {
			if _, skip := skips[strings.ToUpper(e.BatchNumber)]; !skip {
				ex := e.ExpiredDate
				reqBatch, reqExp, reqReason = e.BatchNumber, &ex, "ED terdekat"
				break
			}
		}
	}
	typed := 0
	for _, n := range st.typed {
		typed += n
	}
	var cands []rackCandidate
	for _, e := range rackCandidates(tx, w.task.WarehouseID, w.task.ProductID, w.from.Mult, 8) {
		cands = append(cands, e)
	}
	return gin.H{
		"started": w.task.StartedAt != nil, "boxes": w.task.Boxes, "target": w.task.TargetQty, "scanned": st.total, "typed": typed, "input_total": st.inputTot, "boxes_scanned": st.boxTot,
		"per_box": w.perBox, "max_boxes": w.availBoxes(), "remainder_total": w.remTotal(), "batches": batches,
		"skips": skips, "required_batch": reqBatch, "required_expiry": reqExp, "required_reason": reqReason,
		"from_unit": w.from.Name, "to_unit": w.to.Name, "candidates": cands,
	}, nil
}

func parseRackID(c *gin.Context) (uuid.UUID, bool) { return rackTaskID(c) }

// Jarak minimum antar scan pada satu tugas (menahan scan ganda yang tak sengaja). Tes mengaturnya ke 0.
var rackScanMinGap = 250 * time.Millisecond

// GET /rack-tasks/:id/state — keadaan pengerjaan (untuk melanjutkan di HP).
func RackTaskState(c *gin.Context) {
	id, ok := parseRackID(c)
	if !ok {
		return
	}
	w, err := loadRackWork(database.DB, c, id, false)
	if err != nil {
		rackErrResponse(c, err, "Gagal membaca tugas")
		return
	}
	s, err := w.state(database.DB)
	if err != nil {
		rackErrResponse(c, err, "Gagal membaca tugas")
		return
	}
	utils.SendSuccess(c, "Keadaan tugas", s)
}

type rackStartReq struct {
	ProductBarcode string  `json:"product_barcode"`
	Boxes          float64 `json:"boxes"`
}

// POST /rack-tasks/:id/start — scan barcode obat sekali + jumlah dus baru yang dibuka. Target item otomatis.
func StartRackTask(c *gin.Context) {
	id, ok := parseRackID(c)
	if !ok {
		return
	}
	var req rackStartReq
	if c.ShouldBindJSON(&req) != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	var out gin.H
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		w, err := loadRackWork(tx, c, id, true)
		if err != nil {
			return err
		}
		match := false
		for _, pid := range resolveProductBarcode(tx, companyID, strings.TrimSpace(req.ProductBarcode)) {
			match = match || pid == w.task.ProductID
		}
		if !match {
			return services.RackError("Barcode obat tidak sesuai. Yang harus diisi ulang: " + w.prod.Name)
		}
		boxes := req.Boxes
		if boxes < 0 || math.Abs(boxes-math.Round(boxes)) > 1e-6 {
			return services.RackError("Jumlah dus harus bilangan bulat")
		}
		remTotal := w.remTotal()
		if remTotal < 1-1e-6 && boxes < 1 {
			return services.RackError("Jumlah dus yang dibuka minimal 1")
		}
		if avail := w.availBoxes(); boxes > avail+1e-6 {
			return services.RackError(fmt.Sprintf("Dus utuh yang tersedia hanya %g, tidak bisa membuka %g", avail, boxes))
		}
		st, err := loadScanStat(tx, w.task.ID)
		if err != nil {
			return err
		}
		if st.total > 0 && float64(w.openedBoxes(st.perBatch)) > boxes+1e-6 {
			return services.RackError(fmt.Sprintf("Sudah ada %d item di-scan yang membutuhkan lebih banyak dus. Jumlah dus tidak bisa dikurangi", st.total))
		}
		target := remTotal + boxes*w.perBox
		if float64(st.total) > target+1e-6 {
			return services.RackError("Jumlah dus terlalu kecil untuk item yang sudah di-scan")
		}
		now := time.Now()
		if err := tx.Model(&w.task).Updates(map[string]interface{}{"boxes": boxes, "target_qty": target, "started_at": now}).Error; err != nil {
			return err
		}
		w.task.Boxes, w.task.TargetQty, w.task.StartedAt = boxes, target, &now
		out, err = w.state(tx)
		return err
	})
	if err != nil {
		rackErrResponse(c, err, "Gagal memulai tugas")
		return
	}
	utils.SendSuccess(c, "Tugas dimulai", out)
}

type rackScanReq struct {
	Code   string `json:"code"`
	Source string `json:"source"` // SCAN atau KETIK
	Kind   string `json:"kind"`   // ITEM (default) atau BOX: label dus yang dibuka
}

// POST /rack-tasks/:id/scan — satu scan label item; divalidasi server dan langsung disimpan.
func ScanRackTask(c *gin.Context) {
	id, ok := parseRackID(c)
	if !ok {
		return
	}
	var req rackScanReq
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Code) == "" {
		utils.SendError(c, http.StatusBadRequest, "Kode label kosong", nil)
		return
	}
	userID := c.MustGet("user_id").(uuid.UUID)
	var out gin.H
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		w, err := loadRackWork(tx, c, id, true)
		if err != nil {
			return err
		}
		if w.task.StartedAt == nil {
			return services.RackError("Scan barcode obat dan isi jumlah dus dulu")
		}
		st, err := loadScanStat(tx, w.task.ID)
		if err != nil {
			return err
		}
		if st.lastAt != nil && time.Since(*st.lastAt) < rackScanMinGap {
			return services.RackError("Scan terlalu cepat. Ulangi")
		}
		isBox := strings.EqualFold(req.Kind, "BOX")
		if !isBox && float64(st.total)+1 > w.task.TargetQty+1e-6 {
			return services.RackError("Jumlah sudah cukup")
		}
		if isBox && float64(st.boxTot)+1 > w.task.Boxes+1e-6 {
			return services.RackError("Scan dus sudah sebanyak jumlah dus yang dibuka. Tambah jumlah dus bila membuka dus lain")
		}
		code := strings.TrimSpace(req.Code)
		var chosen *models.ProductBatch
		for i := range w.batches {
			b := &w.batches[i]
			if services.MatchExpiryBarcode(code, b.ExpiryBarcode, w.prod.Code, b.BatchNumber, b.ExpiredDate) && (chosen == nil || b.CurrentQty > chosen.CurrentQty) {
				chosen = b
			}
		}
		if chosen == nil {
			return services.RackError("Label tidak dikenal untuk obat ini. Periksa lagi barangnya")
		}
		if services.IsExpired(chosen.ExpiredDate) {
			return services.RackError(fmt.Sprintf("Batch %s sudah KEDALUWARSA (%s). Jangan dipakai mengisi rak", chosen.BatchNumber, chosen.ExpiredDate.Format("02/01/2006")))
		}
		need := float64(st.perBatch[chosen.BatchNumber]+1) * w.to.Mult
		if isBox {
			need = float64(st.box[chosen.BatchNumber]+1) * w.from.Mult
		}
		if chosen.CurrentQty-chosen.QuarantineQty+0.0001 < need {
			return services.RackError(fmt.Sprintf("Stok batch %s tidak cukup atau sedang dikarantina", chosen.BatchNumber))
		}
		// Aturan urutan buka dus (FEFO / sisa dus terbuka) diperiksa dengan membayangkan satu item lagi dari batch ini.
		// Untuk scan dus, ini memastikan dus yang dibuka memang boleh dibuka sekarang.
		next := map[string]int{}
		for b, n := range st.perBatch {
			next[b] = n
		}
		next[chosen.BatchNumber]++
		if _, err := w.fefoCheck(tx, next); err != nil {
			return err
		}
		if !isBox && float64(w.openedBoxes(next)) > w.task.Boxes+1e-6 {
			return services.RackError("Melebihi jumlah dus yang diisi. Tambah jumlah dus bila membuka dus lain")
		}
		src := "SCAN"
		if strings.EqualFold(req.Source, "KETIK") {
			src = "KETIK"
		}
		kind := "ITEM"
		if isBox {
			kind = "BOX"
		}
		exp := chosen.ExpiredDate
		if err := tx.Create(&models.RackTaskScan{TaskID: w.task.ID, UserID: userID, Code: code, BatchNumber: chosen.BatchNumber, ExpiredDate: &exp, Source: src, Kind: kind, Qty: 1}).Error; err != nil {
			return err
		}
		out, err = w.state(tx)
		return err
	})
	if err != nil {
		rackErrResponse(c, err, "Gagal menyimpan scan")
		return
	}
	utils.SendSuccess(c, "OK", out)
}

// POST /rack-tasks/:id/undo — batalkan scan terakhir (salah scan). Tercatat (voided), tidak dihapus.
func UndoRackScan(c *gin.Context) {
	id, ok := parseRackID(c)
	if !ok {
		return
	}
	var out gin.H
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		w, err := loadRackWork(tx, c, id, true)
		if err != nil {
			return err
		}
		var last models.RackTaskScan
		res := tx.Where("task_id = ? AND voided = false", w.task.ID).Order("created_at DESC").Limit(1).Find(&last)
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return services.RackError("Belum ada scan yang bisa dibatalkan")
		}
		now := time.Now()
		if err := tx.Model(&last).Updates(map[string]interface{}{"voided": true, "voided_at": now}).Error; err != nil {
			return err
		}
		out, err = w.state(tx)
		return err
	})
	if err != nil {
		rackErrResponse(c, err, "Gagal membatalkan scan")
		return
	}
	utils.SendSuccess(c, "Scan terakhir dibatalkan", out)
}

type rackSkipReq struct {
	Batch  string `json:"batch"`
	Reason string `json:"reason"`
}

// POST /rack-tasks/:id/skip — laporkan dus/sisa dus batch tertentu tidak ada fisiknya (alasan wajib; kosong = batalkan laporan).
func SkipRackBatch(c *gin.Context) {
	id, ok := parseRackID(c)
	if !ok {
		return
	}
	var req rackSkipReq
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Batch) == "" {
		utils.SendError(c, http.StatusBadRequest, "Batch wajib diisi", nil)
		return
	}
	var out gin.H
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		w, err := loadRackWork(tx, c, id, true)
		if err != nil {
			return err
		}
		sk := w.skips()
		key := strings.ToUpper(strings.TrimSpace(req.Batch))
		if r := strings.TrimSpace(req.Reason); r == "" {
			delete(sk, key)
		} else {
			sk[key] = r
		}
		b, _ := json.Marshal(sk)
		if err := tx.Model(&w.task).Update("skips", string(b)).Error; err != nil {
			return err
		}
		w.task.Skips = string(b)
		out, err = w.state(tx)
		return err
	})
	if err != nil {
		rackErrResponse(c, err, "Gagal menyimpan laporan")
		return
	}
	utils.SendSuccess(c, "Laporan disimpan", out)
}

// POST /rack-tasks/:id/complete — selesaikan: item yang sudah di-scan pindah ke rak eceran. Sebagian dibolehkan
// (minimal 1 scan); sisanya tetap di dus yang sudah terbuka dan dicatat sebagai sisa dus terbuka.
func CompleteRackTask(c *gin.Context) {
	id, ok := parseRackID(c)
	if !ok {
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	userName := ffUserName(userID)

	var task models.RackTask
	var moved, unscanned int
	var summary []string
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		w, err := loadRackWork(tx, c, id, true)
		if err != nil {
			return err
		}
		task = w.task
		if w.task.StartedAt == nil {
			return services.RackError("Scan barcode obat dan isi jumlah dus dulu")
		}
		st, err := loadScanStat(tx, w.task.ID)
		if err != nil {
			return err
		}
		if st.total < 1 {
			return services.RackError("Belum ada item yang di-scan")
		}
		// Periksa ulang semua batch (stok bisa berubah sejak scan)
		for b, n := range st.perBatch {
			bb, ok := w.byBatch[b]
			if !ok {
				return services.RackError("Batch " + b + " tidak ditemukan lagi")
			}
			if services.IsExpired(bb.ExpiredDate) {
				return services.RackError(fmt.Sprintf("Batch %s sudah KEDALUWARSA. Batalkan scan batch itu", b))
			}
			if bb.CurrentQty-bb.QuarantineQty+0.0001 < float64(n)*w.to.Mult {
				return services.RackError(fmt.Sprintf("Stok batch %s tidak cukup atau sedang dikarantina", b))
			}
		}
		notes, err := w.fefoCheck(tx, st.perBatch)
		if err != nil {
			return err
		}
		if float64(w.openedBoxes(st.perBatch)) > w.task.Boxes+1e-6 {
			return services.RackError("Dus yang terbuka melebihi jumlah dus yang diisi. Tambah jumlah dus")
		}
		// Item yang jumlahnya diinput (tanpa scan tiap item): label dus tiap batch itu wajib di-scan sebanyak dus yang dibuka.
		for b, n := range st.input {
			if n < 1 {
				continue
			}
			if r := services.AllocateOpenBoxes(w.perBox, w.rem, st.perBatch)[b]; st.box[b] < r.NewBoxes {
				return services.RackError(fmt.Sprintf("Scan label dus batch %s dulu (%d dus, baru %d). Jumlah item yang diinput harus disertai scan dus", b, r.NewBoxes, st.box[b]))
			}
		}
		if _, err := services.MoveRackItems(tx, w.task.WarehouseID, w.task.ProductID, w.task.FromUnitID, w.task.ToUnitID, float64(st.total)); err != nil {
			return err
		}
		moved = st.total
		unscanned = st.inputTot
		partial := float64(st.total) < w.task.TargetQty-1e-6
		res := services.AllocateOpenBoxes(w.perBox, w.rem, st.perBatch)
		names := make([]string, 0, len(res))
		for b := range res {
			names = append(names, b)
		}
		sort.Strings(names)
		for _, b := range names {
			r := res[b]
			bb := w.byBatch[b]
			// sisa dus terbuka: perbarui atau hapus baris batch ini
			if _, had := w.rem[b]; had || r.Remainder > 1e-6 {
				if err := upsertRemainder(tx, w, b, bb.ExpiredDate, r.Remainder, userName); err != nil {
					return err
				}
			}
			if r.Remainder > 1e-6 {
				summary = append(summary, fmt.Sprintf("sisa dus terbuka batch %s: %g %s", b, r.Remainder, w.to.Name))
			}
			if st.perBatch[b] == 0 {
				continue
			}
			exp := bb.ExpiredDate
			entry := models.RackMovementLog{
				CompanyID: companyID, WarehouseID: w.task.WarehouseID, ProductID: w.task.ProductID, TaskID: &w.task.ID, Type: "REPLENISH",
				FromUnitID: w.task.FromUnitID, ToUnitID: w.task.ToUnitID, FromQty: float64(r.NewBoxes), ToQty: float64(st.perBatch[b]),
				BatchNumber: b, ExpiredDate: &exp, Scanned: st.perBatch[b] - st.input[b], Typed: st.typed[b], Input: st.input[b], Partial: partial,
				Override: len(notes) > 0, OverrideNote: strings.Join(notes, "; "), UserID: userID, UserName: userName,
			}
			if err := tx.Create(&entry).Error; err != nil {
				return err
			}
		}
		now := time.Now()
		return tx.Model(&w.task).Updates(map[string]interface{}{"status": models.RackTaskDone, "done_by": userID, "done_by_name": userName, "done_at": now}).Error
	})
	if err != nil {
		rackErrResponse(c, err, "Gagal menyelesaikan tugas rak")
		return
	}
	c.Set("audit_note", fmt.Sprintf("isi ulang rak +%d item", moved))
	if out, err := services.EvaluateRack(database.DB, task.WarehouseID, task.ProductID); err != nil {
		log.Printf("[RackTask] tugas lanjutan gagal dibuat: %v", err)
	} else {
		services.ScheduleRackOutcome(out)
	}
	pushRackEvent(companyID, id, "rack_done", userID)
	msg := fmt.Sprintf("Rak terisi +%d", moved)
	if unscanned > 0 {
		msg += fmt.Sprintf(" • %d item tidak di-scan satu per satu (jumlah diinput). Ada kemungkinan terjadi kesalahan, pastikan jumlah di rak sesuai", unscanned)
	}
	if len(summary) > 0 {
		msg += " • " + strings.Join(summary, "; ")
	}
	utils.SendSuccess(c, msg, gin.H{"moved": moved, "remainders": summary})
}

func upsertRemainder(tx *gorm.DB, w *rackWork, batch string, exp time.Time, qty float64, userName string) error {
	if qty <= 1e-6 {
		return tx.Where("warehouse_id = ? AND product_id = ? AND to_unit_id = ? AND batch_number = ?", w.task.WarehouseID, w.task.ProductID, w.to.UnitID, batch).
			Delete(&models.OpenBoxRemainder{}).Error
	}
	res := tx.Model(&models.OpenBoxRemainder{}).
		Where("warehouse_id = ? AND product_id = ? AND to_unit_id = ? AND batch_number = ?", w.task.WarehouseID, w.task.ProductID, w.to.UnitID, batch).
		Updates(map[string]interface{}{"qty": qty})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected > 0 {
		return nil
	}
	e := exp
	tid := w.task.ID
	return tx.Create(&models.OpenBoxRemainder{CompanyID: w.task.CompanyID, WarehouseID: w.task.WarehouseID, ProductID: w.task.ProductID, ToUnitID: w.to.UnitID,
		BatchNumber: batch, ExpiredDate: &e, Qty: qty, TaskID: &tid, OpenedBy: userName}).Error
}

// GET /rack-tasks/remainders — sisa dus terbuka (belum dipindah ke rak eceran) untuk laporan web.
func ListOpenRemainders(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var rows []map[string]interface{}
	err := database.DB.Raw(`SELECT r.id, r.created_at, r.updated_at, r.batch_number, r.expired_date, r.qty, r.opened_by, p.id AS product_id, p.code AS product_code,
			p.name AS product_name, w.name AS warehouse_name, COALESCE(u.name, '') AS unit
		FROM open_box_remainders r
		JOIN products p ON p.id = r.product_id JOIN warehouses w ON w.id = r.warehouse_id LEFT JOIN units u ON u.id = r.to_unit_id
		WHERE r.company_id = ? AND r.deleted_at IS NULL AND r.qty > 0 AND r.warehouse_id IN (?)
		ORDER BY r.created_at ASC`, companyID, viewWarehouseIDs(c)).Scan(&rows).Error
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membaca sisa dus terbuka", err.Error())
		return
	}
	utils.SendSuccess(c, "Sisa dus terbuka", rows)
}

type rackInputReq struct {
	Batch string `json:"batch"`
	Qty   int    `json:"qty"`
}

// POST /rack-tasks/:id/input — jumlah item yang dipindah untuk satu batch diisi langsung (tanpa scan tiap item), mis. bila
// barcode ikut dus. Label dus batch itu tetap wajib di-scan: jumlah tidak boleh melebihi isi dus yang sudah di-scan
// ditambah sisa dus terbuka. Isian sebelumnya untuk batch yang sama diganti; 0 = hapus.
func InputRackQty(c *gin.Context) {
	id, ok := parseRackID(c)
	if !ok {
		return
	}
	var req rackInputReq
	if c.ShouldBindJSON(&req) != nil || strings.TrimSpace(req.Batch) == "" || req.Qty < 0 {
		utils.SendError(c, http.StatusBadRequest, "Batch dan jumlah wajib diisi (jumlah tidak boleh negatif)", nil)
		return
	}
	userID := c.MustGet("user_id").(uuid.UUID)
	var out gin.H
	err := database.DB.Transaction(func(tx *gorm.DB) error {
		w, err := loadRackWork(tx, c, id, true)
		if err != nil {
			return err
		}
		if w.task.StartedAt == nil {
			return services.RackError("Scan barcode obat dan isi jumlah dus dulu")
		}
		st, err := loadScanStat(tx, w.task.ID)
		if err != nil {
			return err
		}
		var bb *models.ProductBatch
		for i := range w.batches {
			if strings.EqualFold(w.batches[i].BatchNumber, strings.TrimSpace(req.Batch)) {
				bb = &w.batches[i]
			}
		}
		if bb == nil {
			return services.RackError("Batch tidak ditemukan untuk obat ini")
		}
		b := bb.BatchNumber
		if req.Qty > 0 && services.IsExpired(bb.ExpiredDate) {
			return services.RackError(fmt.Sprintf("Batch %s sudah KEDALUWARSA (%s). Jangan dipakai mengisi rak", b, bb.ExpiredDate.Format("02/01/2006")))
		}
		scannedItems := st.perBatch[b] - st.input[b]
		newBatch := scannedItems + req.Qty
		capacity := float64(st.box[b])*w.perBox + w.rem[b]
		if float64(newBatch) > capacity+1e-6 {
			return services.RackError(fmt.Sprintf("Jumlah melebihi isi dus yang sudah di-scan (maksimal %g %s). Scan label dus batch %s dulu", capacity, w.to.Name, b))
		}
		if float64(st.total-st.perBatch[b]+newBatch) > w.task.TargetQty+1e-6 {
			return services.RackError(fmt.Sprintf("Melebihi target %g %s", w.task.TargetQty, w.to.Name))
		}
		if req.Qty > 0 {
			if bb.CurrentQty-bb.QuarantineQty+0.0001 < float64(newBatch)*w.to.Mult {
				return services.RackError(fmt.Sprintf("Stok batch %s tidak cukup atau sedang dikarantina", b))
			}
			next := map[string]int{}
			for k, n := range st.perBatch {
				next[k] = n
			}
			next[b] = newBatch
			if _, err := w.fefoCheck(tx, next); err != nil {
				return err
			}
			if float64(w.openedBoxes(next)) > w.task.Boxes+1e-6 {
				return services.RackError("Melebihi jumlah dus yang diisi. Tambah jumlah dus bila membuka dus lain")
			}
		}
		now := time.Now()
		if err := tx.Model(&models.RackTaskScan{}).Where("task_id = ? AND batch_number = ? AND source = 'INPUT' AND voided = false", w.task.ID, b).
			Updates(map[string]interface{}{"voided": true, "voided_at": now}).Error; err != nil {
			return err
		}
		if req.Qty > 0 {
			exp := bb.ExpiredDate
			if err := tx.Create(&models.RackTaskScan{TaskID: w.task.ID, UserID: userID, Code: "INPUT", BatchNumber: b, ExpiredDate: &exp, Source: "INPUT", Kind: "ITEM", Qty: req.Qty}).Error; err != nil {
				return err
			}
		}
		out, err = w.state(tx)
		return err
	})
	if err != nil {
		rackErrResponse(c, err, "Gagal menyimpan jumlah")
		return
	}
	utils.SendSuccess(c, "Jumlah disimpan", out)
}
