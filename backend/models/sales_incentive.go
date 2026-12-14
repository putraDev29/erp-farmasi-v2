package models

// Insentif sales multi level (Manager → SPV → Sales).
// Dasar insentif = faktur yang sudah LUNAS (nilai barang, tanpa PPN & ongkir), masuk di bulan lunasnya.
// Dihitung per bulan (DRAFT), dikunci, lalu dibayar (jurnal Biaya Komisi).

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

// IncentiveTier: berlaku bila pencapaian LEBIH DARI MinPct (tepat 80% masih tingkat di bawahnya).
type IncentiveTier struct {
	MinPct float64 `json:"min_pct"`
	Rate   float64 `json:"rate"`  // insentif sistem (%)
	Bonus  float64 `json:"bonus"` // bonus omzet (%), ditambahkan ke insentif sistem
}

// IncentiveOutletBonus: bonus sales bila outlet baru sebulan mencapai Count.
type IncentiveOutletBonus struct {
	Count  int     `json:"count"`
	Amount float64 `json:"amount"`
}

// IncentiveScheme: satu skema per unit usaha.
type IncentiveScheme struct {
	BaseModel
	CompanyID   uuid.UUID       `gorm:"type:uuid;not null;uniqueIndex" json:"company_id"`
	SalesRate   float64         `gorm:"type:numeric(6,3);default:2" json:"sales_rate"`     // SPV / Manager yang menjual sendiri tanpa target pribadi
	SpvRate     float64         `gorm:"type:numeric(6,3);default:1" json:"spv_rate"`       // aturan lama, sekarang lewat SpvTiers
	ManagerRate float64         `gorm:"type:numeric(6,3);default:0.5" json:"manager_rate"` // aturan lama, sekarang lewat ManagerTiers
	TiersJSON   string          `gorm:"type:text" json:"-"`
	Tiers       []IncentiveTier `gorm:"-" json:"tiers"` // Sales: omzet pribadi
	// SPV / Manager: omzet tim terhadap target tim (jumlah target bawahannya)
	SpvTiersJSON     string          `gorm:"type:text" json:"-"`
	SpvTiers         []IncentiveTier `gorm:"-" json:"spv_tiers"`
	ManagerTiersJSON string          `gorm:"type:text" json:"-"`
	ManagerTiers     []IncentiveTier `gorm:"-" json:"manager_tiers"`
	// Outlet baru: faktur pertamanya lunas di bulan outlet didaftarkan (+ OutletWindow bulan)
	OutletTarget      int                    `gorm:"default:3" json:"outlet_target"`
	OutletWindow      int                    `gorm:"default:0" json:"outlet_window"`
	OutletBonusJSON   string                 `gorm:"type:text" json:"-"`
	OutletBonus       []IncentiveOutletBonus `gorm:"-" json:"outlet_bonus"`
	OutletSpvRate     float64                `gorm:"type:numeric(15,2);default:50000" json:"outlet_spv_rate"`     // Rp per outlet baru bawahan
	OutletManagerRate float64                `gorm:"type:numeric(15,2);default:25000" json:"outlet_manager_rate"` // Rp per outlet baru bawahan
	// Anti rebutan pelanggan (0 = tidak dipakai)
	LockMonths  int `gorm:"default:3" json:"lock_months"`
	ReleaseDays int `gorm:"default:30" json:"release_days"`
	// Faktur belum lunas lewat dari N bulan harus diganti sales (dipotong Keuangan); insentifnya tetap diberikan setelah lunas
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
	IncentiveKindOverdue  = "POTONGAN"     // sales mengganti faktur yang belum lunas > N bulan (dicatat Keuangan)
	IncentiveKindRefund   = "PENGEMBALIAN" // penggantian dikembalikan
	IncentiveKindOutlet   = "OUTLET"       // bonus outlet baru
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
	Rate        float64    `gorm:"type:numeric(6,3);default:0" json:"rate"`       // insentif sistem
	BonusRate   float64    `gorm:"type:numeric(6,3);default:0" json:"bonus_rate"` // bonus omzet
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
	PersonalBase    float64    `gorm:"type:numeric(15,2);default:0" json:"personal_base"` // omzet lunas penjualan sendiri (netto retur)
	TeamBase        float64    `gorm:"type:numeric(15,2);default:0" json:"team_base"`     // omzet lunas tim (SPV / Manager)
	AchievementPct  float64    `gorm:"type:numeric(10,2);default:0" json:"achievement_pct"`
	SalesRate       float64    `gorm:"type:numeric(6,3);default:0" json:"sales_rate"`
	SalesBonusRate  float64    `gorm:"type:numeric(6,3);default:0" json:"sales_bonus_rate"`
	TeamTarget      float64    `gorm:"type:numeric(15,2);default:0" json:"team_target"`
	TeamPct         float64    `gorm:"type:numeric(10,2);default:0" json:"team_pct"`
	TeamRate        float64    `gorm:"type:numeric(6,3);default:0" json:"team_rate"`
	TeamBonusRate   float64    `gorm:"type:numeric(6,3);default:0" json:"team_bonus_rate"`
	OutletTarget    int        `gorm:"default:0" json:"outlet_target"`
	OutletCount     int        `gorm:"default:0" json:"outlet_count"`
	TeamOutletCount int        `gorm:"default:0" json:"team_outlet_count"`
	BonusAmount     float64    `gorm:"type:numeric(15,2);default:0" json:"bonus_amount"`  // bonus omzet
	OutletAmount    float64    `gorm:"type:numeric(15,2);default:0" json:"outlet_amount"` // bonus outlet baru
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

// SalesTarget: target satu sales untuk satu bulan. Tanpa baris ini berlaku target tetap di Master Sales.
type SalesTarget struct {
	BaseModel
	CompanyID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	SalesRepID   uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:idx_sales_target" json:"sales_rep_id"`
	Period       string     `gorm:"size:7;not null;uniqueIndex:idx_sales_target" json:"period"`
	TargetOmzet  float64    `gorm:"type:numeric(15,2);not null" json:"target_omzet"`
	TargetOutlet int        `gorm:"not null" json:"target_outlet"`
	UpdatedBy    *uuid.UUID `gorm:"type:uuid" json:"updated_by"`
}

// IncentiveDeduction: penggantian faktur macet oleh sales. Amount negatif = dikembalikan ke sales.
type IncentiveDeduction struct {
	BaseModel
	CompanyID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	SalesRepID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"sales_rep_id"`
	SaleID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"sale_id"`
	InvoiceNo   string     `gorm:"size:60" json:"invoice_no"`
	Customer    string     `gorm:"size:150" json:"customer"`
	Period      string     `gorm:"size:7;not null;index" json:"period"` // bulan insentif yang dipotong
	Amount      float64    `gorm:"type:numeric(15,2);not null" json:"amount"`
	Note        string     `gorm:"size:200" json:"note"`
	CreatedBy   uuid.UUID  `gorm:"type:uuid" json:"created_by"`
	CancelledAt *time.Time `json:"cancelled_at"`
	CancelledBy *uuid.UUID `gorm:"type:uuid" json:"cancelled_by"`
	RefundOfID  *uuid.UUID `gorm:"type:uuid;index" json:"refund_of_id"`
}

// CustomerVisit: check-in sales di pelanggan lewat aplikasi HP (jam server).
type CustomerVisit struct {
	BaseModel
	CompanyID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	CustomerID uuid.UUID  `gorm:"type:uuid;not null;index" json:"customer_id"`
	SalesRepID *uuid.UUID `gorm:"type:uuid;index" json:"sales_rep_id"`
	UserID     uuid.UUID  `gorm:"type:uuid;not null" json:"user_id"`
	VisitedAt  time.Time  `gorm:"not null;index" json:"visited_at"`
	Note       string     `gorm:"size:500" json:"note"`
	// Lokasi HP saat check-in; kosong = GPS mati / izin ditolak
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
	Accuracy  float64  `gorm:"not null;default:0" json:"accuracy"` // meter
	Address   string   `gorm:"size:500;not null;default:''" json:"address"`
}

// CustomerSalesLog: riwayat sales penanggung jawab pelanggan. UserID kosong = sistem (lepas otomatis).
type CustomerSalesLog struct {
	BaseModel
	CompanyID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	CustomerID uuid.UUID  `gorm:"type:uuid;not null;index" json:"customer_id"`
	FromRepID  *uuid.UUID `gorm:"type:uuid" json:"from_rep_id"`
	ToRepID    *uuid.UUID `gorm:"type:uuid" json:"to_rep_id"`
	UserID     *uuid.UUID `gorm:"type:uuid" json:"user_id"`
	Note       string     `gorm:"size:200" json:"note"`
}
