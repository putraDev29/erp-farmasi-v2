package models

import (
	"time"

	"github.com/google/uuid"
)

// Status RackTask.
const (
	RackTaskNew     = "BARU"    // menunggu diambil petugas gudang
	RackTaskClaimed = "DIAMBIL" // sedang dikerjakan satu petugas
	RackTaskDone    = "SELESAI"
	RackTaskCancel  = "BATAL" // ditutup sistem: rak sudah terisi atau dus sumber habis
)

// RackTask: tugas gudang memindahkan stok dari rak satuan besar ke rak satuan kecil (isi ulang rak eceran).
// Dibuat otomatis setelah transaksi stok bila sisa di rak eceran <= batas isi ulang. Satu tugas terbuka
// per gudang + obat + satuan tujuan (indeks unik parsial).
type RackTask struct {
	BaseModel
	CompanyID   uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	WarehouseID uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:ux_rack_task_open,where:(status = 'BARU' OR status = 'DIAMBIL') AND deleted_at IS NULL" json:"warehouse_id"`
	ProductID   uuid.UUID `gorm:"type:uuid;not null;index;uniqueIndex:ux_rack_task_open" json:"product_id"`
	Type        string    `gorm:"size:12;not null;default:'REPLENISH'" json:"type"`
	FromUnitID  uuid.UUID `gorm:"type:uuid;not null" json:"from_unit_id"`
	ToUnitID    uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:ux_rack_task_open" json:"to_unit_id"`
	FromQty     float64   `gorm:"type:numeric(15,4);not null" json:"from_qty"`  // jumlah satuan besar yang dibuka
	ToQty       float64   `gorm:"type:numeric(15,4);not null" json:"to_qty"`    // jumlah satuan kecil hasilnya
	RackQty     float64   `gorm:"type:numeric(15,4);default:0" json:"rack_qty"` // sisa rak tujuan saat tugas dibuat (satuan kecil)
	Status      string    `gorm:"size:12;not null;default:'BARU';index" json:"status"`

	ClaimedBy     *uuid.UUID `gorm:"type:uuid" json:"claimed_by"`
	ClaimedByName string     `gorm:"size:100" json:"claimed_by_name"`
	ClaimedAt     *time.Time `json:"claimed_at"`
	DoneBy        *uuid.UUID `gorm:"type:uuid" json:"done_by"`
	DoneByName    string     `gorm:"size:100" json:"done_by_name"`
	DoneAt        *time.Time `json:"done_at"`
	NotifiedAt    *time.Time `json:"notified_at"`
	CancelNote    string     `gorm:"size:200" json:"cancel_note"`
	CancelledAt   *time.Time `json:"cancelled_at"`

	// Pengerjaan: jumlah dus baru yang dibuka (diisi petugas) dan target item = sisa dus terbuka + dus × isi per dus
	Boxes     float64    `gorm:"type:numeric(15,4);default:0" json:"boxes"`
	TargetQty float64    `gorm:"type:numeric(15,4);default:0" json:"target_qty"`
	StartedAt *time.Time `json:"started_at"`
	Skips     string     `gorm:"type:text" json:"skips"` // JSON {batch: alasan}: dus ber-ED lebih dekat yang fisiknya tidak ada

	// Batch yang harus dibuka lebih dulu (ED terdekat yang layak jual) saat tugas dibuat.
	InstructedBatch  string     `gorm:"size:100" json:"instructed_batch"`
	InstructedExpiry *time.Time `json:"instructed_expiry"`
}

// RackMovementLog: jejak permanen perpindahan stok antar rak. Hanya ditambah, tidak pernah diubah atau dihapus.
type RackMovementLog struct {
	BaseModel
	CompanyID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	WarehouseID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"warehouse_id"`
	ProductID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"product_id"`
	TaskID       *uuid.UUID `gorm:"type:uuid;index" json:"task_id"`
	Type         string     `gorm:"size:12;not null" json:"type"` // REPLENISH, UBAH_RAK, BUKA_DUS, SESUAIKAN
	FromUnitID   uuid.UUID  `gorm:"type:uuid;not null" json:"from_unit_id"`
	ToUnitID     uuid.UUID  `gorm:"type:uuid;not null" json:"to_unit_id"`
	FromQty      float64    `gorm:"type:numeric(15,4);not null" json:"from_qty"`
	ToQty        float64    `gorm:"type:numeric(15,4);not null" json:"to_qty"`
	BatchNumber  string     `gorm:"size:100" json:"batch_number"`
	ExpiredDate  *time.Time `json:"expired_date"`
	Scanned      int        `gorm:"default:0" json:"scanned"`       // jumlah label item yang di-scan
	PastedLabels int        `gorm:"default:0" json:"pasted_labels"` // data lama saja (fitur tempel manual sudah dihapus)
	Typed        int        `gorm:"default:0" json:"typed"`         // dari jumlah scan, berapa kode yang diketik (bukan kamera)
	Input        int        `gorm:"default:0" json:"input"`         // item yang jumlahnya diinput tanpa di-scan (scan dus tetap wajib)
	Partial      bool       `gorm:"default:false" json:"partial"`   // selesai sebagian: sisa dus tetap terbuka
	Override     bool       `gorm:"default:false;index" json:"override"`
	OverrideNote string     `gorm:"type:text" json:"override_note"` // batch ED lebih dekat yang dilewati beserta alasannya
	RackName     string     `gorm:"size:100" json:"rack_name"`      // rak yang diubah (UBAH_RAK)
	Note         string     `gorm:"type:text" json:"note"`          // keterangan perubahan manual dari master item (rak lama → baru, dll)
	UserID       uuid.UUID  `gorm:"type:uuid;not null" json:"user_id"`
	UserName     string     `gorm:"size:100" json:"user_name"`
}

// RackStockAlert: peringatan untuk Purchasing & Admin — rak eceran sudah di bawah batas isi ulang tetapi tidak ada
// dus utuh yang bisa dibuka (stok perlu dipesan). Satu peringatan terbuka per gudang + obat + satuan; tertutup
// otomatis begitu kondisinya hilang (stok masuk atau rak terisi).
type RackStockAlert struct {
	BaseModel
	CompanyID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	WarehouseID uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:ux_rack_alert_open,where:status = 'BUKA' AND deleted_at IS NULL" json:"warehouse_id"`
	ProductID   uuid.UUID  `gorm:"type:uuid;not null;index;uniqueIndex:ux_rack_alert_open" json:"product_id"`
	UnitID      uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:ux_rack_alert_open" json:"unit_id"` // satuan eceran yang menipis
	RackQty     float64    `gorm:"type:numeric(15,4);default:0" json:"rack_qty"`                     // sisa rak saat peringatan dibuat
	TotalQty    float64    `gorm:"type:numeric(15,4);default:0" json:"total_qty"`                    // saldo gudang, satuan dasar
	Status      string     `gorm:"size:10;not null;default:'BUKA';index" json:"status"`              // BUKA / SELESAI
	NotifiedAt  *time.Time `json:"notified_at"`
	ResolvedAt  *time.Time `json:"resolved_at"`
}

// RackTaskScan: satu scan label item pada tugas rak (progres tersimpan di server). Draft: dibuang bila tugas dilepas.
// Stok baru berpindah saat tugas diselesaikan.
type RackTaskScan struct {
	BaseModel
	TaskID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"task_id"`
	UserID      uuid.UUID  `gorm:"type:uuid;not null" json:"user_id"`
	Code        string     `gorm:"size:200" json:"code"`
	BatchNumber string     `gorm:"size:100;index" json:"batch_number"`
	ExpiredDate *time.Time `json:"expired_date"`
	Source      string     `gorm:"size:8;default:'SCAN'" json:"source"` // SCAN (kamera/scanner) atau KETIK
	Kind        string     `gorm:"size:6;default:'ITEM'" json:"kind"`   // ITEM (label item) atau BOX (label dus)
	Qty         int        `gorm:"default:1" json:"qty"`                // jumlah item; baris INPUT = jumlah yang diketik tanpa scan
	Voided      bool       `gorm:"default:false" json:"voided"`         // dibatalkan petugas (scan terakhir salah)
	VoidedAt    *time.Time `json:"voided_at"`
}

// OpenBoxRemainder: sisa item dari dus yang sudah dibuka tetapi belum dipindah ke rak eceran, per batch.
// Muncul otomatis sebagai target tugas isi ulang berikutnya.
type OpenBoxRemainder struct {
	BaseModel
	CompanyID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	WarehouseID uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:ux_open_box,where:deleted_at IS NULL" json:"warehouse_id"`
	ProductID   uuid.UUID  `gorm:"type:uuid;not null;index;uniqueIndex:ux_open_box" json:"product_id"`
	ToUnitID    uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:ux_open_box" json:"to_unit_id"` // satuan eceran tujuan
	BatchNumber string     `gorm:"size:100;not null;uniqueIndex:ux_open_box" json:"batch_number"`
	ExpiredDate *time.Time `json:"expired_date"`
	Qty         float64    `gorm:"type:numeric(15,4);not null;default:0" json:"qty"` // sisa item (satuan tujuan)
	TaskID      *uuid.UUID `gorm:"type:uuid" json:"task_id"`                         // tugas yang membuka dus
	OpenedBy    string     `gorm:"size:100" json:"opened_by"`
}
