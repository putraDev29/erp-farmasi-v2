package models

// Insentif sales multi level (Manager → SPV → Sales).
// Dasar insentif = pembayaran yang benar-benar masuk (nilai barang, tanpa PPN & ongkir),
// dihitung per bulan, lalu disetujui dan dibayar (jurnal Biaya Komisi).

import (
	"time"

	"github.com/google/uuid"
)

const (
	SalesLevelSales   = "SALES"
	SalesLevelSPV     = "SPV"
	SalesLevelManager = "MANAGER"
)

// SalesLevelRank: urutan level; atasan harus berlevel lebih tinggi dari bawahannya.
func SalesLevelRank(level string) int {
	switch level {
	case SalesLevelManager:
		return 3
	case SalesLevelSPV:
		return 2
	default:
		return 1
	}
}

// SalesRepHistory: posisi sales (atasan & level) sejak tanggal tertentu.
// Dipakai agar insentif mengikuti struktur yang berlaku saat pembayaran diterima.
type SalesRepHistory struct {
	BaseModel
	CompanyID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	SalesRepID uuid.UUID  `gorm:"type:uuid;not null;index" json:"sales_rep_id"`
	ParentID   *uuid.UUID `gorm:"type:uuid" json:"parent_id"`
	Level      string     `gorm:"size:20;not null" json:"level"`
	ValidFrom  time.Time  `gorm:"not null;index" json:"valid_from"`
	ChangedBy  *uuid.UUID `gorm:"type:uuid" json:"changed_by"`
}

// IncentiveTier: tarif sales bertingkat menurut % pencapaian target bulanan.
type IncentiveTier struct {
	MinPct float64 `json:"min_pct"`
	Rate   float64 `json:"rate"`
}

// IncentiveScheme: satu skema per unit usaha.
type IncentiveScheme struct {
	BaseModel
	CompanyID   uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex" json:"company_id"`
	SalesRate   float64         `gorm:"type:numeric(6,3);default:2" json:"sales_rate"`     // tarif dasar sales bila tidak ada target / tingkat
	SpvRate     float64         `gorm:"type:numeric(6,3);default:1" json:"spv_rate"`       // override SPV atas penjualan tim
	ManagerRate float64         `gorm:"type:numeric(6,3);default:0.5" json:"manager_rate"` // override Manager atas penjualan tim
	TiersJSON   string          `gorm:"type:text" json:"-"`
	Tiers       []IncentiveTier `gorm:"-" json:"tiers"`
	// Potongan tagihan macet: tarif × sisa tagihan, dikembalikan saat lunas
	OverdueEnabled bool       `gorm:"default:true" json:"overdue_enabled"`
	OverdueMonths  int        `gorm:"default:6" json:"overdue_months"`
	UpdatedBy      *uuid.UUID `gorm:"type:uuid" json:"updated_by"`
}

const (
	IncentiveDraft    = "DRAFT"
	IncentiveApproved = "DISETUJUI"
	IncentivePaid     = "DIBAYAR"
)

// IncentivePeriod: hasil hitung insentif satu bulan (YYYY-MM).
type IncentivePeriod struct {
	BaseModel
	CompanyID    uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:idx_incentive_period" json:"company_id"`
	Period       string     `gorm:"size:7;not null;uniqueIndex:idx_incentive_period" json:"period"`
	Status       string     `gorm:"size:20;default:'DRAFT'" json:"status"`
	TotalAmount  float64    `gorm:"type:numeric(15,2);default:0" json:"total_amount"`
	SchemeJSON   string     `gorm:"type:text" json:"-"` // salinan skema saat dihitung
	CalculatedAt *time.Time `json:"calculated_at"`
	CalculatedBy *uuid.UUID `gorm:"type:uuid" json:"calculated_by"`
	ApprovedAt   *time.Time `json:"approved_at"`
	ApprovedBy   *uuid.UUID `gorm:"type:uuid" json:"approved_by"`
	PaidAt       *time.Time `json:"paid_at"`
	PaidBy       *uuid.UUID `gorm:"type:uuid" json:"paid_by"`
	Notes        string     `gorm:"type:text" json:"notes"`
}

const (
	IncentiveKindSales    = "PENJUALAN"    // tarif sales atas pembayaran masuk dari penjualan sendiri
	IncentiveKindOverride = "OVERRIDE"     // tarif SPV / Manager atas penjualan tim (termasuk penjualan sendiri)
	IncentiveKindReturn   = "RETUR"        // retur mengurangi dasar di bulan retur
	IncentiveKindOverdue  = "POTONGAN"     // tagihan belum lunas > N bulan
	IncentiveKindRefund   = "PENGEMBALIAN" // potongan dikembalikan karena tagihan sudah lunas
	IncentiveKindCarry    = "SALDO"        // total minus periode sebelumnya (tidak dibayar) dibawa ke periode ini
)

// IncentiveLine: rincian insentif per penerima per sumber (faktur / pembayaran).
type IncentiveLine struct {
	BaseModel
	CompanyID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	PeriodID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"period_id"`
	SalesRepID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"sales_rep_id"`  // penerima
	SourceRepID uuid.UUID  `gorm:"type:uuid;not null;index" json:"source_rep_id"` // sales yang menjual
	SaleID      *uuid.UUID `gorm:"type:uuid;index" json:"sale_id"`
	RefNo       string     `gorm:"size:60" json:"ref_no"`
	Customer    string     `gorm:"size:150" json:"customer"`
	Kind        string     `gorm:"size:20;not null;index" json:"kind"`
	Level       string     `gorm:"size:20" json:"level"` // level penerima saat itu
	Date        time.Time  `json:"date"`
	Base        float64    `gorm:"type:numeric(15,2);default:0" json:"base"`
	Rate        float64    `gorm:"type:numeric(6,3);default:0" json:"rate"`
	Amount      float64    `gorm:"type:numeric(15,2);default:0" json:"amount"`
	Note        string     `gorm:"size:200" json:"note"`
}

// IncentivePayout: ringkasan per penerima dalam satu periode (slip), terhubung ke pembayaran komisi.
type IncentivePayout struct {
	BaseModel
	CompanyID       uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	PeriodID        uuid.UUID  `gorm:"type:uuid;not null;index" json:"period_id"`
	SalesRepID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"sales_rep_id"`
	Level           string     `gorm:"size:20" json:"level"`
	Target          float64    `gorm:"type:numeric(15,2);default:0" json:"target"`
	PersonalBase    float64    `gorm:"type:numeric(15,2);default:0" json:"personal_base"` // pembayaran masuk penjualan sendiri (netto retur)
	TeamBase        float64    `gorm:"type:numeric(15,2);default:0" json:"team_base"`     // dasar override (tim)
	AchievementPct  float64    `gorm:"type:numeric(8,2);default:0" json:"achievement_pct"`
	SalesRate       float64    `gorm:"type:numeric(6,3);default:0" json:"sales_rate"`
	SalesAmount     float64    `gorm:"type:numeric(15,2);default:0" json:"sales_amount"`
	OverrideAmount  float64    `gorm:"type:numeric(15,2);default:0" json:"override_amount"`
	ReturnAmount    float64    `gorm:"type:numeric(15,2);default:0" json:"return_amount"`
	OverdueAmount   float64    `gorm:"type:numeric(15,2);default:0" json:"overdue_amount"`
	RefundAmount    float64    `gorm:"type:numeric(15,2);default:0" json:"refund_amount"`
	CarryAmount     float64    `gorm:"type:numeric(15,2);default:0" json:"carry_amount"` // saldo minus periode lalu
	TotalAmount     float64    `gorm:"type:numeric(15,2);default:0" json:"total_amount"`
	CommissionPayID *uuid.UUID `gorm:"type:uuid" json:"commission_pay_id"`
	PaymentNo       string     `gorm:"size:50" json:"payment_no"`

	SalesRep *SalesRepresentative `gorm:"foreignKey:SalesRepID" json:"sales_rep,omitempty"`
}
