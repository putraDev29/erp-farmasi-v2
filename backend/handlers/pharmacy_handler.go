package handlers

import (
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// PharmacyHandler: fitur operasional apotek & CDOB —
// Resep, Shift Kasir, Log Suhu, Berita Acara Pemusnahan.
type PharmacyHandler struct{}

func NewPharmacyHandler() *PharmacyHandler { return &PharmacyHandler{} }

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// =====================================================================
// RESEP
// =====================================================================

type prescriptionItemReq struct {
	RNo          int       `json:"r_no"`
	IsCompound   bool      `json:"is_compound"`
	CompoundName string    `json:"compound_name"`
	CompoundForm string    `json:"compound_form"`
	CompoundQty  float64   `json:"compound_qty"`
	ProductID    uuid.UUID `json:"product_id" binding:"required"`
	UnitID       uuid.UUID `json:"unit_id" binding:"required"`
	Qty          float64   `json:"qty" binding:"required"`
	UnitPrice    float64   `json:"unit_price"`
	Signa        string    `json:"signa"`
	LabelType    string    `json:"label_type"`
}

type prescriptionReq struct {
	ID             *uuid.UUID            `json:"id"` // dibuat di form: berkas resep diunggah memakai id ini sebelum disimpan
	WarehouseID    uuid.UUID             `json:"warehouse_id" binding:"required"`
	OriginalID     *uuid.UUID            `json:"original_id"` // diisi saat menebus iter
	PrescribedDate *time.Time            `json:"prescribed_date"`
	DoctorName     string                `json:"doctor_name"`
	DoctorSIP      string                `json:"doctor_sip"`
	DoctorAddress  string                `json:"doctor_address"`
	PatientName    string                `json:"patient_name"`
	PatientAge     string                `json:"patient_age"`
	PatientGender  string                `json:"patient_gender"`
	PatientAddress string                `json:"patient_address"`
	PatientPhone   string                `json:"patient_phone"`
	IterCount      int                   `json:"iter_count"`
	Tuslah         float64               `json:"tuslah"`
	Embalase       float64               `json:"embalase"`
	Discount       float64               `json:"discount"`
	PaymentType    string                `json:"payment_type"` // TUNAI, NON_TUNAI, BPJS, ASURANSI
	CustomerID     *uuid.UUID            `json:"customer_id"`  // penjamin (BPJS / asuransi) sebagai pelanggan piutang
	Guarantor      string                `json:"guarantor"`
	Pharmacist     string                `json:"pharmacist"`
	Notes          string                `json:"notes"`
	Payments       []CheckoutPayment     `json:"payments"`
	Items          []prescriptionItemReq `json:"items" binding:"required"`
}

func requireApotek(c *gin.Context) bool {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var bt string
	database.DB.Model(&models.Company{}).Where("id = ?", companyID).Pluck("business_type", &bt)
	if strings.ToUpper(bt) != "APOTEK" {
		utils.SendError(c, http.StatusForbidden, "Menu Resep hanya tersedia untuk unit usaha Apotek", nil)
		return false
	}
	return true
}

// GET /prescriptions?search=&start_date=&end_date=
func (h *PharmacyHandler) GetPrescriptions(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	q := database.DB.Model(&models.Prescription{}).Where("company_id = ?", companyID).Scopes(branchScope(c, "branch_id"))
	if s := strings.TrimSpace(c.Query("search")); s != "" {
		like := "%" + strings.ToLower(s) + "%"
		q = q.Where("LOWER(prescription_no) LIKE ? OR LOWER(patient_name) LIKE ? OR LOWER(doctor_name) LIKE ?", like, like, like)
	}
	if s := c.Query("start_date"); s != "" {
		q = q.Where("date >= ?", s)
	}
	if e := c.Query("end_date"); e != "" {
		q = q.Where("date < ?", inclusiveEndDate(e))
	}
	if c.Query("iter_open") == "true" {
		q = q.Where("iter_count > iter_used AND original_id IS NULL AND status = 'SELESAI'")
	}
	var rows []models.Prescription
	q.Preload("Sale", func(db *gorm.DB) *gorm.DB { return db.Select("id, invoice_no, payment_status, remaining_amount") }).
		Order("date DESC").Limit(500).Find(&rows)
	utils.SendSuccess(c, "Daftar resep", rows)
}

// GET /prescriptions/:id
func (h *PharmacyHandler) GetPrescription(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var p models.Prescription
	if err := database.DB.Where("company_id = ? AND id = ?", companyID, c.Param("id")).
		Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("r_no, created_at") }).
		Preload("Items.Product").Preload("Items.Unit").Preload("Sale").Preload("Warehouse").Preload("User").
		First(&p).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Resep tidak ditemukan", nil)
		return
	}
	var company models.Company
	database.DB.First(&company, companyID)
	var branch models.Branch
	database.DB.First(&branch, p.BranchID)
	utils.SendSuccess(c, "Detail resep", gin.H{"prescription": p, "company": company, "branch": branch})
}

// GET /prescriptions/doctors — daftar dokter yang pernah menulis resep (untuk isian otomatis)
func (h *PharmacyHandler) GetDoctors(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	type doc struct {
		DoctorName    string `json:"doctor_name"`
		DoctorSIP     string `gorm:"column:doctor_sip" json:"doctor_sip"`
		DoctorAddress string `json:"doctor_address"`
		Count         int    `json:"count"`
	}
	var rows []doc
	database.DB.Raw(`SELECT doctor_name, MAX(doctor_s_ip) AS doctor_sip, MAX(doctor_address) AS doctor_address, COUNT(*) AS count
		FROM prescriptions WHERE company_id = ? AND deleted_at IS NULL GROUP BY doctor_name ORDER BY count DESC LIMIT 300`, companyID).Scan(&rows)
	utils.SendSuccess(c, "Daftar dokter", rows)
}

// POST /prescriptions — simpan & tebus resep (sekaligus membuat penjualan tipe RESEP)
func (h *PharmacyHandler) CreatePrescription(c *gin.Context) {
	if !requireApotek(c) {
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)

	var req prescriptionReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data resep tidak valid", err.Error())
		return
	}
	req.DoctorName = strings.TrimSpace(req.DoctorName)
	req.PatientName = strings.TrimSpace(req.PatientName)
	if req.DoctorName == "" || req.PatientName == "" {
		utils.SendError(c, http.StatusBadRequest, "Nama dokter dan nama pasien wajib diisi", nil)
		return
	}
	if len(req.Items) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Obat pada resep tidak boleh kosong", nil)
		return
	}
	var wh models.Warehouse
	if err := database.DB.Where("id = ? AND branch_id = ?", req.WarehouseID, branchID).First(&wh).Error; err != nil {
		utils.SendError(c, http.StatusBadRequest, "Gudang tidak ditemukan di cabang aktif", nil)
		return
	}

	tx := database.DB.Begin()
	defer func() {
		if r := recover(); r != nil {
			tx.Rollback()
			panic(r)
		}
	}()
	fail := func(status int, msg string) {
		tx.Rollback()
		utils.SendError(c, status, msg, nil)
	}

	// Penebusan iter: salin data dokter / pasien dari resep asal
	var original *models.Prescription
	if req.OriginalID != nil && *req.OriginalID != uuid.Nil {
		var o models.Prescription
		if err := tx.Where("company_id = ? AND id = ?", companyID, *req.OriginalID).First(&o).Error; err != nil {
			fail(http.StatusBadRequest, "Resep asal (iter) tidak ditemukan")
			return
		}
		if o.IterUsed >= o.IterCount {
			fail(http.StatusBadRequest, fmt.Sprintf("Iter resep %s sudah habis (%d dari %d kali)", o.PrescriptionNo, o.IterUsed, o.IterCount))
			return
		}
		original = &o
	}

	// Hitung harga: harga jual dari master bila tidak dikirim
	var subtotal float64
	items := make([]models.PrescriptionItem, 0, len(req.Items))
	checkout := make([]CheckoutItem, 0, len(req.Items))
	rxName := ""
	for i, it := range req.Items {
		if it.Qty <= 0 {
			fail(http.StatusBadRequest, fmt.Sprintf("Jumlah obat baris %d harus lebih dari 0", i+1))
			return
		}
		var p models.Product
		if err := tx.Where("company_id = ? AND id = ?", companyID, it.ProductID).First(&p).Error; err != nil {
			fail(http.StatusBadRequest, fmt.Sprintf("Obat baris %d tidak ditemukan", i+1))
			return
		}
		if p.DistributionChannel == "PBF_ONLY" {
			fail(http.StatusBadRequest, fmt.Sprintf("Obat '%s' hanya untuk distribusi PBF, tidak dapat diserahkan di apotek", p.Name))
			return
		}
		if rxName == "" && (p.RequiresPrescription || needsRx(p.DrugClassification) || isStrictRx(p.DrugClassification)) {
			rxName = p.Name
		}
		price := it.UnitPrice
		if price <= 0 {
			price = p.SellingPrice
		}
		rNo := it.RNo
		if rNo <= 0 {
			rNo = i + 1
		}
		label := strings.ToUpper(strings.TrimSpace(it.LabelType))
		if label != "BIRU" {
			label = "PUTIH"
		}
		line := round2(it.Qty * price)
		subtotal += line
		items = append(items, models.PrescriptionItem{
			RNo: rNo, IsCompound: it.IsCompound, CompoundName: it.CompoundName, CompoundForm: strings.ToUpper(it.CompoundForm),
			CompoundQty: it.CompoundQty, ProductID: it.ProductID, UnitID: it.UnitID, Qty: it.Qty, UnitPrice: price,
			TotalAmount: line, Signa: it.Signa, LabelType: label,
		})
		checkout = append(checkout, CheckoutItem{ProductID: it.ProductID, UnitID: it.UnitID, Qty: it.Qty, UnitPrice: price})
	}
	// Tebus iter memakai berkas resep asalnya
	if rxName != "" && original == nil && (req.ID == nil || !hasResep(tx, companyID, *req.ID)) {
		fail(http.StatusBadRequest, fmt.Sprintf("Obat '%s' wajib resep. Unggah foto atau PDF resep dokter dulu.", rxName))
		return
	}
	fees := round2(math.Max(0, req.Tuslah) + math.Max(0, req.Embalase))
	discount := round2(math.Max(0, req.Discount))
	total := round2(subtotal + fees - discount)
	if total < 0 {
		fail(http.StatusBadRequest, "Diskon melebihi total resep")
		return
	}

	payType := strings.ToUpper(strings.TrimSpace(req.PaymentType))
	if payType == "" {
		payType = "TUNAI"
	}
	custID := resolveKasirCustomer(tx, companyID)
	if payType == "BPJS" || payType == "ASURANSI" {
		if req.CustomerID == nil || *req.CustomerID == uuid.Nil {
			fail(http.StatusBadRequest, "Pilih pelanggan penjamin (BPJS / asuransi) untuk resep yang ditagihkan")
			return
		}
		custID = *req.CustomerID
	}

	var totalPaid float64
	for _, p := range req.Payments {
		totalPaid += p.Amount
	}
	if payType == "TUNAI" || payType == "NON_TUNAI" {
		if totalPaid+0.001 < total {
			fail(http.StatusBadRequest, fmt.Sprintf("Pembayaran kurang. Total resep Rp %s", formatRupiahPlain(total)))
			return
		}
	}
	changeAmount, remaining, payStatus := 0.0, 0.0, "PAID"
	switch {
	case totalPaid >= total:
		changeAmount = round2(totalPaid - total)
	case totalPaid > 0:
		remaining, payStatus = round2(total-totalPaid), "PARTIAL"
	default:
		remaining, payStatus = total, "UNPAID"
	}

	invNo, err := services.GenerateDocNumber(tx, companyID, "SI")
	if err != nil {
		fail(http.StatusInternalServerError, "Gagal membuat nomor penjualan")
		return
	}
	rxNo, err := services.GenerateDocNumber(tx, companyID, "RSP")
	if err != nil {
		fail(http.StatusInternalServerError, "Gagal membuat nomor resep")
		return
	}

	now := time.Now()
	notes := fmt.Sprintf("Resep %s - dr. %s - Pasien %s", rxNo, req.DoctorName, req.PatientName)
	if fees > 0 {
		notes += fmt.Sprintf(" (Tuslah Rp %s, Embalase Rp %s)", formatRupiahPlain(req.Tuslah), formatRupiahPlain(req.Embalase))
	}
	sale := models.Sale{
		CompanyID: companyID, BranchID: branchID, WarehouseID: req.WarehouseID, CustomerID: custID,
		InvoiceNo: invNo, Date: now, DueDate: now.AddDate(0, 0, 30), Type: "RESEP", Channel: "KASIR",
		Status: "POSTED", PaymentStatus: payStatus, Subtotal: subtotal, Discount: discount,
		// Tuslah & embalase dicatat di ShippingFee agar Total = Subtotal - Diskon + biaya resep
		ShippingFee: fees, TotalAmount: total, PaidAmount: round2(totalPaid - changeAmount),
		ChangeAmount: changeAmount, RemainingAmount: remaining, Notes: notes,
		CustomerSPType: "RESEP", CustomerSPNumber: rxNo, CustomerSPDate: &now,
		DeliveryMethod: "DIAMBIL", ComputerName: getComputerName(c, ""), CreatedBy: userID,
	}
	if err := tx.Create(&sale).Error; err != nil {
		fail(http.StatusInternalServerError, "Gagal menyimpan penjualan resep: "+err.Error())
		return
	}

	creq := CheckoutRequest{WarehouseID: req.WarehouseID, Type: "RESEP", Channel: "KASIR", Discount: discount,
		Items: checkout, Payments: req.Payments}
	if status, msg := postSaleLinesTx(tx, &sale, creq, "POS", totalPaid, changeAmount, remaining, 0, companyID, branchID, userID); status != 0 {
		fail(status, msg)
		return
	}

	rx := models.Prescription{
		CompanyID: companyID, BranchID: branchID, WarehouseID: req.WarehouseID, SaleID: &sale.ID,
		PrescriptionNo: rxNo, Date: now, PrescribedDate: req.PrescribedDate,
		DoctorName: req.DoctorName, DoctorSIP: req.DoctorSIP, DoctorAddress: req.DoctorAddress,
		PatientName: req.PatientName, PatientAge: req.PatientAge, PatientGender: strings.ToUpper(req.PatientGender),
		PatientAddress: req.PatientAddress, PatientPhone: req.PatientPhone, IterCount: req.IterCount,
		Subtotal: subtotal, Tuslah: req.Tuslah, Embalase: req.Embalase, Discount: discount, TotalAmount: total,
		PaymentType: payType, Guarantor: req.Guarantor, Pharmacist: req.Pharmacist, Notes: req.Notes,
		Status: "SELESAI", CreatedBy: userID, Items: items,
	}
	if req.ID != nil && *req.ID != uuid.Nil {
		rx.ID = *req.ID
	}
	if original != nil {
		rx.OriginalID = &original.ID
		rx.IterCount = 0
		rx.DoctorName, rx.DoctorSIP, rx.DoctorAddress = original.DoctorName, original.DoctorSIP, original.DoctorAddress
		rx.PrescribedDate = original.PrescribedDate
		if err := tx.Model(&models.Prescription{}).Where("id = ?", original.ID).
			Update("iter_used", gorm.Expr("iter_used + 1")).Error; err != nil {
			fail(http.StatusInternalServerError, "Gagal memperbarui iter resep")
			return
		}
	}
	if err := tx.Create(&rx).Error; err != nil {
		fail(http.StatusInternalServerError, "Gagal menyimpan resep: "+err.Error())
		return
	}
	if err := tx.Commit().Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan resep", err.Error())
		return
	}
	rx.Sale = &sale
	utils.SendCreated(c, "Resep berhasil disimpan & diserahkan", rx)
}

// =====================================================================
// SHIFT KASIR
// =====================================================================

// shiftTotals: penjualan kasir (POS / RESEP / channel KASIR) oleh user sejak shift dibuka.
func shiftTotals(tx *gorm.DB, s *models.CashierShift, until time.Time) {
	type agg struct {
		Cash    float64
		NonCash float64
		Change  float64
		Count   int
	}
	var a agg
	tx.Raw(`SELECT
			COALESCE(SUM(CASE WHEN UPPER(sp.method) IN ('CASH','TUNAI') THEN sp.amount ELSE 0 END),0) AS cash,
			COALESCE(SUM(CASE WHEN UPPER(sp.method) NOT IN ('CASH','TUNAI') THEN sp.amount ELSE 0 END),0) AS non_cash
		FROM sale_payments sp JOIN sales s ON s.id = sp.sale_id
		WHERE s.company_id = ? AND s.branch_id = ? AND s.created_by = ? AND s.deleted_at IS NULL AND sp.deleted_at IS NULL
		  AND s.status <> 'CANCELLED' AND (s.channel = 'KASIR' OR s.type IN ('POS','RESEP','RETAIL_KASIR'))
		  AND s.created_at >= ? AND s.created_at <= ?`, s.CompanyID, s.BranchID, s.UserID, s.OpenedAt, until).Scan(&a)
	tx.Raw(`SELECT COALESCE(SUM(change_amount),0) AS change, COUNT(*) AS count FROM sales s
		WHERE s.company_id = ? AND s.branch_id = ? AND s.created_by = ? AND s.deleted_at IS NULL
		  AND s.status <> 'CANCELLED' AND (s.channel = 'KASIR' OR s.type IN ('POS','RESEP','RETAIL_KASIR'))
		  AND s.created_at >= ? AND s.created_at <= ?`, s.CompanyID, s.BranchID, s.UserID, s.OpenedAt, until).Row().Scan(&a.Change, &a.Count)
	s.CashSales = round2(a.Cash - a.Change)
	s.NonCashSales = round2(a.NonCash)
	s.TxCount = a.Count
	s.ExpectedCash = round2(s.OpeningCash + s.CashSales)
}

// GET /cashier-shifts/current
func (h *PharmacyHandler) GetCurrentShift(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var s models.CashierShift
	if err := database.DB.Where("company_id = ? AND branch_id = ? AND user_id = ? AND status = 'OPEN'", companyID, branchID, userID).
		Order("opened_at DESC").First(&s).Error; err != nil {
		utils.SendSuccess(c, "Belum ada shift terbuka", nil)
		return
	}
	shiftTotals(database.DB, &s, time.Now())
	utils.SendSuccess(c, "Shift aktif", s)
}

// GET /cashier-shifts
func (h *PharmacyHandler) GetShifts(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	q := database.DB.Where("company_id = ?", companyID).Scopes(branchScope(c, "branch_id"))
	if s := c.Query("start_date"); s != "" {
		q = q.Where("opened_at >= ?", s)
	}
	if e := c.Query("end_date"); e != "" {
		q = q.Where("opened_at < ?", inclusiveEndDate(e))
	}
	var rows []models.CashierShift
	q.Preload("User", func(db *gorm.DB) *gorm.DB { return db.Select("id, username, full_name") }).
		Order("opened_at DESC").Limit(300).Find(&rows)
	now := time.Now()
	for i := range rows {
		if rows[i].Status == "OPEN" {
			shiftTotals(database.DB, &rows[i], now)
		}
	}
	utils.SendSuccess(c, "Daftar shift kasir", rows)
}

// POST /cashier-shifts/open {opening_cash, notes}
func (h *PharmacyHandler) OpenShift(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		OpeningCash float64 `json:"opening_cash"`
		Notes       string  `json:"notes"`
	}
	_ = c.ShouldBindJSON(&req)
	var n int64
	database.DB.Model(&models.CashierShift{}).Where("company_id = ? AND branch_id = ? AND user_id = ? AND status = 'OPEN'", companyID, branchID, userID).Count(&n)
	if n > 0 {
		utils.SendError(c, http.StatusBadRequest, "Masih ada shift yang belum ditutup", nil)
		return
	}
	tx := database.DB.Begin()
	no, err := services.GenerateDocNumber(tx, companyID, "SHF")
	if err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat nomor shift", nil)
		return
	}
	s := models.CashierShift{CompanyID: companyID, BranchID: branchID, UserID: userID, ShiftNo: no,
		OpenedAt: time.Now(), OpeningCash: math.Max(0, req.OpeningCash), Status: "OPEN", Notes: req.Notes}
	if err := tx.Create(&s).Error; err != nil {
		tx.Rollback()
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuka shift", err.Error())
		return
	}
	if !commitTx(c, tx) {
		return
	}
	utils.SendCreated(c, "Shift kasir dibuka", s)
}

// POST /cashier-shifts/:id/close {counted_cash, deposited_to, notes}
func (h *PharmacyHandler) CloseShift(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		CountedCash float64 `json:"counted_cash"`
		DepositedTo string  `json:"deposited_to"`
		Notes       string  `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tutup shift tidak valid", err.Error())
		return
	}
	var s models.CashierShift
	if err := database.DB.Where("company_id = ? AND id = ?", companyID, c.Param("id")).First(&s).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Shift tidak ditemukan", nil)
		return
	}
	if s.Status != "OPEN" {
		utils.SendError(c, http.StatusBadRequest, "Shift sudah ditutup", nil)
		return
	}
	if s.UserID != userID && !isOwnerCtx(c) {
		utils.SendError(c, http.StatusForbidden, "Shift hanya dapat ditutup oleh kasir yang membukanya atau Owner", nil)
		return
	}
	now := time.Now()
	shiftTotals(database.DB, &s, now)
	s.ClosedAt = &now
	s.CountedCash = round2(req.CountedCash)
	s.Difference = round2(s.CountedCash - s.ExpectedCash)
	s.DepositedTo = req.DepositedTo
	if strings.TrimSpace(req.Notes) != "" {
		s.Notes = strings.TrimSpace(s.Notes + "\n" + req.Notes)
	}
	s.Status = "CLOSED"
	if err := database.DB.Save(&s).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menutup shift", err.Error())
		return
	}
	utils.SendSuccess(c, "Shift kasir ditutup", s)
}

// =====================================================================
// LOG SUHU GUDANG (CDOB rantai dingin)
// =====================================================================

var areaRange = map[string][2]float64{"RUANG": {15, 25}, "SEJUK": {8, 15}, "CHILLER": {2, 8}, "FREEZER": {-25, -15}}

func (h *PharmacyHandler) GetTemperatureLogs(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	q := database.DB.Where("company_id = ?", companyID).Scopes(branchScope(c, "branch_id"))
	if w := c.Query("warehouse_id"); w != "" {
		q = q.Where("warehouse_id = ?", w)
	}
	if s := c.Query("start_date"); s != "" {
		q = q.Where("recorded_at >= ?", s)
	}
	if e := c.Query("end_date"); e != "" {
		q = q.Where("recorded_at < ?", inclusiveEndDate(e))
	}
	var rows []models.TemperatureLog
	q.Preload("Warehouse").Order("recorded_at DESC").Limit(1000).Find(&rows)
	utils.SendSuccess(c, "Log suhu", rows)
}

func (h *PharmacyHandler) CreateTemperatureLog(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	branchID := c.MustGet("branch_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		WarehouseID uuid.UUID  `json:"warehouse_id" binding:"required"`
		Area        string     `json:"area"`
		RecordedAt  *time.Time `json:"recorded_at"`
		Temperature float64    `json:"temperature"`
		Humidity    float64    `json:"humidity"`
		MinAllowed  *float64   `json:"min_allowed"`
		MaxAllowed  *float64   `json:"max_allowed"`
		Action      string     `json:"action"`
		RecordedBy  string     `json:"recorded_by"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data suhu tidak valid", err.Error())
		return
	}
	var wh models.Warehouse
	if err := database.DB.Where("id = ? AND branch_id IN ?", req.WarehouseID, viewBranchIDs(c)).First(&wh).Error; err != nil {
		utils.SendError(c, http.StatusBadRequest, "Gudang tidak ditemukan", nil)
		return
	}
	area := strings.ToUpper(strings.TrimSpace(req.Area))
	if area == "" {
		area = "RUANG"
	}
	rng, ok := areaRange[area]
	if !ok {
		rng = areaRange["RUANG"]
	}
	if req.MinAllowed != nil {
		rng[0] = *req.MinAllowed
	}
	if req.MaxAllowed != nil {
		rng[1] = *req.MaxAllowed
	}
	at := time.Now()
	if req.RecordedAt != nil {
		at = *req.RecordedAt
	}
	out := req.Temperature < rng[0] || req.Temperature > rng[1]
	if out && strings.TrimSpace(req.Action) == "" {
		utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Suhu %.1f°C di luar batas %.0f–%.0f°C. Isi tindakan yang dilakukan.", req.Temperature, rng[0], rng[1]), nil)
		return
	}
	recBy := req.RecordedBy
	if recBy == "" {
		recBy = c.GetString("username")
	}
	log := models.TemperatureLog{CompanyID: companyID, BranchID: wh.BranchID, WarehouseID: wh.ID, Area: area, RecordedAt: at,
		Temperature: req.Temperature, Humidity: req.Humidity, MinAllowed: rng[0], MaxAllowed: rng[1], OutOfRange: out,
		Action: req.Action, RecordedBy: recBy, CreatedBy: userID}
	_ = branchID
	if err := database.DB.Create(&log).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan log suhu", err.Error())
		return
	}
	utils.SendCreated(c, "Log suhu disimpan", log)
}

func (h *PharmacyHandler) DeleteTemperatureLog(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	res := database.DB.Where("company_id = ? AND id = ? AND branch_id IN ?", companyID, c.Param("id"), viewBranchIDs(c)).Delete(&models.TemperatureLog{})
	if res.RowsAffected == 0 {
		utils.SendError(c, http.StatusNotFound, "Log suhu tidak ditemukan", nil)
		return
	}
	utils.SendSuccess(c, "Log suhu dihapus", nil)
}

// =====================================================================
// BERITA ACARA PEMUSNAHAN
// =====================================================================

func (h *PharmacyHandler) GetDestructions(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var rows []models.DrugDestruction
	database.DB.Where("company_id = ?", companyID).Scopes(branchScope(c, "branch_id")).
		Preload("Warehouse").Preload("Items").Order("date DESC").Limit(300).Find(&rows)
	utils.SendSuccess(c, "Daftar pemusnahan", rows)
}

func (h *PharmacyHandler) GetDestruction(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var d models.DrugDestruction
	if err := database.DB.Where("company_id = ? AND id = ?", companyID, c.Param("id")).
		Preload("Warehouse").Preload("Items.Product.BaseUnit").First(&d).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Berita acara tidak ditemukan", nil)
		return
	}
	var company models.Company
	database.DB.First(&company, companyID)
	var branch models.Branch
	database.DB.First(&branch, d.BranchID)
	utils.SendSuccess(c, "Detail berita acara", gin.H{"destruction": d, "company": company, "branch": branch})
}

// POST /inventory/destructions — stok batch dikurangi (Item Keluar) dan dijurnal sebagai beban pemusnahan.
func (h *PharmacyHandler) CreateDestruction(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	var req struct {
		WarehouseID uuid.UUID  `json:"warehouse_id" binding:"required"`
		Date        *time.Time `json:"date"`
		Reason      string     `json:"reason"`
		Method      string     `json:"method"`
		Location    string     `json:"location"`
		Pharmacist  string     `json:"pharmacist"`
		Witness1    string     `json:"witness1"`
		Witness2    string     `json:"witness2"`
		Notes       string     `json:"notes"`
		Items       []struct {
			ProductID   uuid.UUID  `json:"product_id" binding:"required"`
			BatchNumber string     `json:"batch_number"`
			ExpiredDate *time.Time `json:"expired_date"`
			Qty         float64    `json:"qty" binding:"required"`
		} `json:"items" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data pemusnahan tidak valid", err.Error())
		return
	}
	if len(req.Items) == 0 || strings.TrimSpace(req.Pharmacist) == "" || strings.TrimSpace(req.Witness1) == "" {
		utils.SendError(c, http.StatusBadRequest, "Isi minimal 1 obat, nama Apoteker penanggung jawab, dan minimal 1 saksi", nil)
		return
	}
	var wh models.Warehouse
	if err := database.DB.Where("id = ? AND branch_id IN ?", req.WarehouseID, viewBranchIDs(c)).First(&wh).Error; err != nil {
		utils.SendError(c, http.StatusBadRequest, "Gudang tidak ditemukan", nil)
		return
	}
	date := time.Now()
	if req.Date != nil {
		date = *req.Date
	}
	reason := strings.ToUpper(strings.TrimSpace(req.Reason))
	if reason == "" {
		reason = "KEDALUWARSA"
	}

	tx := database.DB.Begin()
	fail := func(status int, msg string) {
		tx.Rollback()
		utils.SendError(c, status, msg, nil)
	}
	docNo, err := services.GenerateDocNumber(tx, companyID, "BAP")
	if err != nil {
		fail(http.StatusInternalServerError, "Gagal membuat nomor berita acara")
		return
	}
	exitNo, err := services.GenerateDocNumber(tx, companyID, "IK")
	if err != nil {
		fail(http.StatusInternalServerError, "Gagal membuat nomor item keluar")
		return
	}
	exit := models.ItemExit{CompanyID: companyID, BranchID: wh.BranchID, WarehouseID: wh.ID, DocNo: exitNo, Date: date,
		AccountCode: "6-4000", Notes: fmt.Sprintf("Pemusnahan %s (%s)", docNo, reason), ComputerName: utils.GetComputerName(c),
		CreatedBy: userID, CreatedByName: c.GetString("username")}
	if err := tx.Create(&exit).Error; err != nil {
		fail(http.StatusInternalServerError, "Gagal menyimpan item keluar")
		return
	}
	d := models.DrugDestruction{CompanyID: companyID, BranchID: wh.BranchID, WarehouseID: wh.ID, ItemExitID: &exit.ID,
		DocNo: docNo, Date: date, Reason: reason, Method: req.Method, Location: req.Location, Pharmacist: req.Pharmacist,
		Witness1: req.Witness1, Witness2: req.Witness2, Notes: req.Notes, CreatedBy: userID}
	if err := tx.Create(&d).Error; err != nil {
		fail(http.StatusInternalServerError, "Gagal menyimpan berita acara")
		return
	}
	var totalCost, totalQty float64
	for _, it := range req.Items {
		var p models.Product
		if err := tx.Where("company_id = ? AND id = ?", companyID, it.ProductID).First(&p).Error; err != nil {
			fail(http.StatusBadRequest, "Obat tidak ditemukan")
			return
		}
		var bal models.StockBalance
		if err := tx.Where("warehouse_id = ? AND product_id = ?", wh.ID, it.ProductID).First(&bal).Error; err != nil || bal.AvailableQty+0.0001 < it.Qty {
			fail(http.StatusBadRequest, fmt.Sprintf("Stok %s di gudang ini tidak mencukupi", p.Name))
			return
		}
		// Batch yang dipilih harus batch itu juga yang berkurang; batch tak terdaftar → stok lama tanpa batch
		var known int64
		tx.Model(&models.ProductBatch{}).Where("warehouse_id = ? AND product_id = ? AND batch_number = ? AND current_qty > 0", wh.ID, it.ProductID, it.BatchNumber).Count(&known)
		_, batches, err := services.MutateStockWithBatches(tx, services.StockMutationParams{
			CompanyID: companyID, BranchID: wh.BranchID, WarehouseID: wh.ID, ProductID: it.ProductID,
			DocType: "ITEM_OUT", DocNo: exitNo, MovementType: "OUT", Qty: it.Qty, UnitCost: bal.AvgCost,
			BatchNumber: it.BatchNumber, ExpiredDate: it.ExpiredDate, StrictBatch: known > 0, FromQuarantine: true,
			Notes: fmt.Sprintf("Pemusnahan %s (%s)", docNo, reason), CreatedBy: userID,
		})
		if err != nil {
			fail(http.StatusBadRequest, err.Error())
			return
		}
		if len(batches) == 0 {
			batches = append(batches, services.DeductedBatchResult{BatchNumber: it.BatchNumber, ExpiredDate: it.ExpiredDate, Qty: it.Qty, CostPrice: bal.AvgCost})
		}
		for _, b := range batches {
			cost := b.CostPrice
			if cost <= 0 {
				cost = bal.AvgCost
			}
			totalCost += cost * b.Qty
			tx.Create(&models.DrugDestructionItem{DestructionID: d.ID, ProductID: it.ProductID, BatchNumber: b.BatchNumber,
				ExpiredDate: b.ExpiredDate, Qty: b.Qty, UnitCost: cost})
			tx.Create(&models.ItemExitItem{ItemExitID: exit.ID, ProductID: p.ID, ProductCode: p.Code, ProductName: p.Name, Qty: b.Qty,
				BatchNumber: b.BatchNumber, ExpiredDate: b.ExpiredDate, UnitCost: cost})
		}
		totalQty += it.Qty
	}
	totalCost = round2(totalCost)
	tx.Model(&exit).Updates(map[string]interface{}{"total_items": totalQty, "total_value": totalCost, "reason": "PEMUSNAHAN"})
	tx.Model(&d).Update("total_value", totalCost)
	if totalCost > 0 {
		inventoryAcc := services.ResolveSettingAccountCode(tx, companyID, "inventory", "1-1300", "Persediaan Barang", "ASSET", "INVENTORY", "DEBIT")
		if _, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{
			CompanyID: companyID, BranchID: wh.BranchID, Date: date, RefType: "ITEM_OUT", RefNo: exitNo,
			Description: fmt.Sprintf("Pemusnahan obat %s", docNo), CreatedBy: userID,
			Entries: []services.JournalEntryParam{
				{AccountCode: services.ResolveSettingAccountCode(tx, companyID, "item_out_expense", "6-4000", "Beban Item Keluar / Pemusnahan / Selisih Stok", "EXPENSE", "OPERATING_EXPENSE", "DEBIT"), Debit: totalCost, Description: "Beban pemusnahan obat " + docNo},
				{AccountCode: inventoryAcc, Credit: totalCost, Description: "Pengurangan persediaan (pemusnahan) " + docNo},
			},
		}); err != nil {
			fail(http.StatusInternalServerError, "Gagal membuat jurnal pemusnahan: "+err.Error())
			return
		}
	}
	if err := tx.Commit().Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan pemusnahan", err.Error())
		return
	}
	d.TotalValue = totalCost
	utils.SendCreated(c, "Berita acara pemusnahan disimpan, stok dikurangi", d)
}
