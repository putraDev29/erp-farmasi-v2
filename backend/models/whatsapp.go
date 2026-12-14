package models

import (
	"time"

	"github.com/google/uuid"
)

// WaSetting: pengaturan persetujuan owner & WhatsApp per unit usaha. Sengaja tidak disimpan di tabel settings,
// karena tabel itu bisa dibaca semua pengguna dan diubah pemegang modul Pengaturan Umum.
type WaSetting struct {
	BaseModel
	CompanyID       uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex" json:"company_id"`
	ApprovalEnabled bool       `gorm:"default:false" json:"approval_enabled"`
	RecipientsJSON  string     `gorm:"type:text" json:"-"` // [{name, phone}]
	ScopesJSON      string     `gorm:"type:text" json:"-"` // ["sales","purchases","returns","payments","orders"]
	UpdatedBy       *uuid.UUID `gorm:"type:uuid" json:"updated_by"`
}

// ApprovalRequest: permohonan ubah / hapus / batal transaksi yang menunggu kode dari owner.
// Kode hanya berlaku untuk pemohon, transaksi, dan isi perubahan (BodyHash) yang sama.
type ApprovalRequest struct {
	BaseModel
	CompanyID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	RequestedBy uuid.UUID  `gorm:"type:uuid;not null;index" json:"requested_by"`
	Action      string     `gorm:"size:100;not null" json:"action"`
	EntityTable string     `gorm:"size:60" json:"-"`
	EntityID    string     `gorm:"size:60;index" json:"entity_id"`
	DocNo       string     `gorm:"size:100" json:"doc_no"`
	Party       string     `gorm:"size:200" json:"party"`
	Amount      float64    `gorm:"type:numeric(15,2);default:0" json:"amount"`
	Changes     string     `gorm:"type:text" json:"changes"`
	Reason      string     `gorm:"type:text;not null" json:"reason"`
	BodyHash    string     `gorm:"size:64;not null" json:"-"`
	DocVersion  string     `gorm:"size:40" json:"-"` // updated_at transaksi saat diajukan
	CodeEnc     string     `gorm:"type:text" json:"-"`
	Attempts    int        `gorm:"default:0" json:"attempts"`
	Status      string     `gorm:"size:20;not null;index" json:"status"` // MENUNGGU, DIPROSES, DISETUJUI, DITOLAK, HANGUS, DIGANTI
	ExpiresAt   time.Time  `gorm:"index" json:"expires_at"`
	DecidedAt   *time.Time `json:"decided_at"`
	DecidedBy   *uuid.UUID `gorm:"type:uuid" json:"decided_by"`
	WaSent      int        `gorm:"default:0" json:"wa_sent"` // jumlah owner yang berhasil dikirimi WA
	WaError     string     `gorm:"type:text" json:"wa_error"`
}

// WaMessage: riwayat dokumen yang dikirim lewat WhatsApp. PDF dibuat server saat dikirim, tidak disimpan.
type WaMessage struct {
	BaseModel
	CompanyID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	Kind        string     `gorm:"size:20;not null;index" json:"kind"` // FAKTUR_JUAL, FAKTUR_BELI, SP
	DocID       uuid.UUID  `gorm:"type:uuid;not null;index" json:"doc_id"`
	SupplierID  *uuid.UUID `gorm:"type:uuid" json:"supplier_id"` // SP multi supplier: lembar milik supplier ini
	DocNo       string     `gorm:"size:100" json:"doc_no"`
	ToPhone     string     `gorm:"size:30;not null" json:"to_phone"`
	ToName      string     `gorm:"size:200" json:"to_name"`
	Caption     string     `gorm:"type:text" json:"caption"`
	FileName    string     `gorm:"size:200" json:"file_name"`
	Status      string     `gorm:"size:20;not null;index" json:"status"` // ANTRE, MENGIRIM, TERKIRIM, DITERIMA, DIBACA, GAGAL
	Error       string     `gorm:"type:text" json:"error"`
	WaID        string     `gorm:"size:80;index" json:"-"`
	CreatedBy   uuid.UUID  `gorm:"type:uuid;not null" json:"created_by"`
	SentAt      *time.Time `json:"sent_at"`
	DeliveredAt *time.Time `json:"delivered_at"`
	ReadAt      *time.Time `json:"read_at"`
}
