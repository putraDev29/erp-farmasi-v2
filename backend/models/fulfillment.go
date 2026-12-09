package models

import (
	"time"

	"github.com/google/uuid"
)

// FulfillmentWorker: status Ready picker / checker (per akun login, bukan per HP).
// Hanya akun Ready yang menerima notifikasi tugas dan boleh mengambil nota.
type FulfillmentWorker struct {
	BaseModel
	UserID     uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex" json:"user_id"`
	CompanyID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	UserName   string     `gorm:"size:100" json:"user_name"`
	Role       string     `gorm:"size:10" json:"role"` // PICKER, CHECKER
	IsReady    bool       `gorm:"default:false;not null" json:"is_ready"`
	ReadyAt    *time.Time `json:"ready_at"`
	LastSeenAt *time.Time `json:"last_seen_at"`
}

// FulfillmentLog: jejak audit alur picking/cek per nota & item (tolak item, catatan masalah,
// batal item, konfirmasi baca, kembali ke rak, peringatan waktu). Dipakai juga untuk recall batch.
type FulfillmentLog struct {
	BaseModel
	CompanyID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	SaleID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"sale_id"`
	SaleItemID  *uuid.UUID `gorm:"type:uuid;index" json:"sale_item_id"`
	Stage       string     `gorm:"size:10" json:"stage"`
	Action      string     `gorm:"size:30;not null" json:"action"` // REJECT_ITEM, PROBLEM, CANCEL_ITEM, CANCEL_ACK, RETURN_RACK, OVERDUE, ...
	ProductName string     `gorm:"size:200" json:"product_name"`
	BatchNumber string     `gorm:"size:100" json:"batch_number"`
	Qty         float64    `gorm:"type:numeric(15,4);default:0" json:"qty"`
	Note        string     `gorm:"type:text" json:"note"`
	UserID      *uuid.UUID `gorm:"type:uuid" json:"user_id"`
	UserName    string     `gorm:"size:100" json:"user_name"`
}

// SaleItemCancel: item yang dibatalkan Admin karena pelanggan mengubah pesanan.
// Picker wajib konfirmasi baca; bila barang sudah terlanjur diambil, wajib scan "Kembalikan ke Rak".
type SaleItemCancel struct {
	BaseModel
	CompanyID       uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	SaleID          uuid.UUID  `gorm:"type:uuid;not null;index" json:"sale_id"`
	InvoiceNo       string     `gorm:"size:50" json:"invoice_no"`
	SaleItemID      uuid.UUID  `gorm:"type:uuid;not null" json:"sale_item_id"`
	ProductID       uuid.UUID  `gorm:"type:uuid;not null" json:"product_id"`
	ProductCode     string     `gorm:"size:100" json:"product_code"`
	ProductName     string     `gorm:"size:200" json:"product_name"`
	UnitName        string     `gorm:"size:50" json:"unit_name"`
	Qty             float64    `gorm:"type:numeric(15,4);not null" json:"qty"`
	Reason          string     `gorm:"type:text" json:"reason"`
	PickedQty       float64    `gorm:"type:numeric(15,4);default:0" json:"picked_qty"` // sudah terlanjur diambil picker
	PickedInfo      string     `gorm:"type:text" json:"picked_info"`                   // JSON [{batch, expired_date, qty, base_qty, cost}]
	Posted          bool       `gorm:"default:false" json:"posted"`                    // stok sudah dibukukan keluar (setelah lulus cek)
	Status          string     `gorm:"size:20;not null;index" json:"status"`           // MENUNGGU_BACA, KEMBALI_RAK, SELESAI
	PickerID        *uuid.UUID `gorm:"type:uuid;index" json:"picker_id"`
	CancelledBy     uuid.UUID  `gorm:"type:uuid;not null" json:"cancelled_by"`
	CancelledByName string     `gorm:"size:100" json:"cancelled_by_name"`
	AckAt           *time.Time `json:"ack_at"`
	AckByName       string     `gorm:"size:100" json:"ack_by_name"`
	ReturnedAt      *time.Time `json:"returned_at"`
	ReturnedByName  string     `gorm:"size:100" json:"returned_by_name"`
	// Dibatalkan saat nota di posisi checker: item tetap tampil di HP checker sampai checker konfirmasi.
	NeedCheckerAck   bool       `gorm:"default:false" json:"need_checker_ack"`
	CheckerID        *uuid.UUID `gorm:"type:uuid" json:"checker_id"`
	CheckerAckAt     *time.Time `json:"checker_ack_at"`
	CheckerAckByName string     `gorm:"size:100" json:"checker_ack_by_name"`
}

// ShipGroup: beberapa invoice pelanggan + alamat sama yang dikirim bareng (1 DO & 1 label gabungan,
// nomor invoice tetap terpisah).
type ShipGroup struct {
	BaseModel
	CompanyID  uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	GroupNo    string    `gorm:"size:50;not null;index" json:"group_no"`
	CustomerID uuid.UUID `gorm:"type:uuid;not null;index" json:"customer_id"`
	Status     string    `gorm:"size:20;not null;default:'AKTIF'" json:"status"` // AKTIF, DIKIRIM, BATAL
	CreatedBy  uuid.UUID `gorm:"type:uuid;not null" json:"created_by"`
}

// FakturPrintJob: antrean cetak faktur ke PC "Stasiun Cetak".
// Checker menekan Cetak Faktur di HP → job ANTRI → halaman Stasiun Cetak (web) mencetak otomatis → DICETAK.
// Kind ASLI = cetak pertama oleh checker (wajib sebelum masuk Pengiriman); SALINAN = cetak ulang oleh Admin.
type FakturPrintJob struct {
	BaseModel
	CompanyID       uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	SaleID          uuid.UUID  `gorm:"type:uuid;not null;index" json:"sale_id"`
	InvoiceNo       string     `gorm:"size:50" json:"invoice_no"`
	Kind            string     `gorm:"size:10;not null;default:'ASLI'" json:"kind"` // ASLI, SALINAN
	Reason          string     `gorm:"type:text" json:"reason"`                     // alasan cetak ulang
	Status          string     `gorm:"size:12;not null;index" json:"status"`        // ANTRI, PROSES, DICETAK, GAGAL
	RequestedBy     uuid.UUID  `gorm:"type:uuid;not null" json:"requested_by"`
	RequestedByName string     `gorm:"size:100" json:"requested_by_name"`
	StationName     string     `gorm:"size:100" json:"station_name"`
	ClaimedAt       *time.Time `json:"claimed_at"`
	PrintedAt       *time.Time `json:"printed_at"`
	Error           string     `gorm:"type:text" json:"error"`
	WarnedAt        *time.Time `json:"-"` // peringatan "stasiun cetak tidak merespons" sudah dikirim
}
