package models

import (
	"time"

	"github.com/google/uuid"
)

// BarcodeClaim: usulan pendaftaran barcode pabrik dari HP gudang. Barcode baru berlaku (masuk ke
// products.barcode / unit_conversions.barcode) hanya setelah AKTIF: dicocokkan dua orang berbeda
// atau disetujui checker / admin. Riwayat tidak pernah dihapus.
type BarcodeClaim struct {
	BaseModel
	CompanyID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	ProductID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"product_id"`
	UnitID       uuid.UUID  `gorm:"type:uuid;not null" json:"unit_id"`        // satuan pemilik barcode (dasar atau satuan besar)
	ConversionID *uuid.UUID `gorm:"type:uuid" json:"conversion_id,omitempty"` // nil = satuan dasar
	Barcode      string     `gorm:"size:50;not null;index" json:"barcode"`
	Status       string     `gorm:"size:12;not null;index" json:"status"` // MENUNGGU, AKTIF, DITOLAK, KONFLIK, DIGANTI
	Source       string     `gorm:"size:12;not null" json:"source"`       // SCAN, OPNAME
	SetBy        uuid.UUID  `gorm:"type:uuid;not null" json:"set_by"`
	SetByName    string     `gorm:"size:100" json:"set_by_name"`
	VerifiedBy   *uuid.UUID `gorm:"type:uuid" json:"verified_by,omitempty"`
	VerifiedName string     `gorm:"size:100" json:"verified_by_name"`
	VerifiedAt   *time.Time `json:"verified_at,omitempty"`
	VerifyHow    string     `gorm:"size:12" json:"verify_how"` // KONSENSUS, CHECKER, ADMIN
	Note         string     `gorm:"size:200" json:"note"`
}

// StockOpnameCount: satu hitungan (scan atau ketik) oleh satu penghitung. Jumlah fisik baris lembar
// = jumlah semua hitungan yang belum dibatalkan, sehingga beberapa orang bisa menghitung bersamaan
// tanpa saling menimpa. Hitungan tidak dihapus: dibatalkan (VoidedAt) dengan alasan.
type StockOpnameCount struct {
	BaseModel
	OpnameID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"opname_id"`
	ItemID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"item_id"`
	CounterID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"counter_id"`
	CounterName string     `gorm:"size:100" json:"counter_name"`
	Qty         float64    `gorm:"type:numeric(15,4);not null" json:"qty"` // satuan dasar; ADJUST web boleh negatif
	InputQty    float64    `gorm:"type:numeric(15,4)" json:"input_qty"`
	UnitID      *uuid.UUID `gorm:"type:uuid" json:"unit_id,omitempty"`
	Source      string     `gorm:"size:10;not null" json:"source"` // SCAN, MANUAL, WEB, PAS (stok pas dari HP: Qty = stok sistem, tidak ditampilkan ke penghitung)
	Barcode     string     `gorm:"size:100" json:"barcode"`
	VoidedAt    *time.Time `json:"voided_at,omitempty"`
	VoidedBy    string     `gorm:"size:100" json:"voided_by"`
	VoidReason  string     `gorm:"size:200" json:"void_reason"`
}
