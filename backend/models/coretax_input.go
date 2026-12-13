package models

import (
	"time"

	"github.com/google/uuid"
)

// CoretaxInputInvoice: satu baris Faktur Pajak Masukan dari file unduhan Coretax (sheet "data").
// Hanya data pembanding; tidak mengubah pembelian. Impor ulang memperbarui baris dengan nomor yang sama.
type CoretaxInputInvoice struct {
	BaseModel
	CompanyID        uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:idx_coretax_input_no,priority:1" json:"company_id"`
	TaxInvoiceNo     string     `gorm:"size:30;not null;uniqueIndex:idx_coretax_input_no,priority:2" json:"tax_invoice_no"`
	SellerNPWP       string     `gorm:"column:seller_npwp;size:30;index" json:"seller_npwp"`
	SellerName       string     `gorm:"size:200" json:"seller_name"`
	TaxDate          time.Time  `gorm:"type:date;not null" json:"tax_date"`
	PeriodMonth      int        `gorm:"not null;index:idx_coretax_input_period,priority:2" json:"period_month"`
	PeriodYear       int        `gorm:"not null;index:idx_coretax_input_period,priority:1" json:"period_year"`
	CreditPeriod     string     `gorm:"size:40" json:"credit_period"`                   // masa & tahun pengkreditan, kosong = belum dikreditkan
	Status           string     `gorm:"size:30;not null" json:"status"`                 // APPROVED, CREDITED, CANCELED, AMENDED, ...
	SalePrice        float64    `gorm:"type:numeric(18,2);default:0" json:"sale_price"` // Harga Jual/Penggantian/DPP
	OtherTaxBase     float64    `gorm:"type:numeric(18,2);default:0" json:"other_tax_base"`
	VAT              float64    `gorm:"column:vat;type:numeric(18,2);default:0" json:"vat"`
	Total            float64    `gorm:"type:numeric(18,2);default:0" json:"total"`
	STLG             float64    `gorm:"column:stlg;type:numeric(18,2);default:0" json:"stlg"`
	Recorder         string     `gorm:"size:150" json:"recorder"`
	Reference        string     `gorm:"size:255" json:"reference"`
	SP2D             string     `gorm:"column:sp2d;size:100" json:"sp2d"`
	IsValid          bool       `json:"is_valid"`
	Reported         bool       `json:"reported"`
	ReportedBySeller bool       `json:"reported_by_seller"`
	ImportedAt       time.Time  `json:"imported_at"`
	ImportedBy       uuid.UUID  `gorm:"type:uuid" json:"imported_by"`
	PurchaseID       *uuid.UUID `gorm:"type:uuid;index" json:"purchase_id"` // dipasangkan manual oleh user
	// Selisih yang sudah dicek user. Berlaku selama angkanya tidak berubah (ReviewSign).
	ReviewNote string     `gorm:"size:500" json:"review_note"`
	ReviewSign string     `gorm:"size:255" json:"-"`
	ReviewedAt *time.Time `json:"reviewed_at"`
	ReviewedBy *uuid.UUID `gorm:"type:uuid" json:"reviewed_by"`
}
