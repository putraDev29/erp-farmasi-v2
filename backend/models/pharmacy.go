package models

import (
	"time"

	"github.com/google/uuid"
)

// Prescription: Resep dokter (khusus unit Apotek).
// Setiap resep yang ditebus menghasilkan satu Sale bertipe RESEP sehingga stok (FEFO),
// jurnal, kas dan laporan mengikuti alur penjualan yang sudah ada.
type Prescription struct {
	BaseModel
	CompanyID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID       uuid.UUID  `gorm:"type:uuid;not null;index" json:"branch_id"`
	WarehouseID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"warehouse_id"`
	SaleID         *uuid.UUID `gorm:"type:uuid;index" json:"sale_id"`
	PrescriptionNo string     `gorm:"size:50;index;not null" json:"prescription_no"`
	Date           time.Time  `gorm:"not null" json:"date"`
	PrescribedDate *time.Time `json:"prescribed_date"` // tanggal resep ditulis dokter
	// Dokter
	DoctorName    string `gorm:"size:150;not null" json:"doctor_name"`
	DoctorSIP     string `gorm:"size:100" json:"doctor_sip"`
	DoctorAddress string `gorm:"size:255" json:"doctor_address"`
	// Pasien
	PatientName    string `gorm:"size:150;not null" json:"patient_name"`
	PatientAge     string `gorm:"size:30" json:"patient_age"`
	PatientGender  string `gorm:"size:1" json:"patient_gender"` // L / P
	PatientAddress string `gorm:"size:255" json:"patient_address"`
	PatientPhone   string `gorm:"size:30" json:"patient_phone"`
	// Iter: resep boleh diulang n kali. Penebusan ulang menunjuk ke resep asal.
	IterCount  int        `gorm:"default:0" json:"iter_count"`
	IterUsed   int        `gorm:"default:0" json:"iter_used"`
	OriginalID *uuid.UUID `gorm:"type:uuid;index" json:"original_id"`
	// Biaya
	Subtotal    float64            `gorm:"type:numeric(15,2);default:0" json:"subtotal"`
	Tuslah      float64            `gorm:"type:numeric(15,2);default:0" json:"tuslah"`   // jasa resep / racik
	Embalase    float64            `gorm:"type:numeric(15,2);default:0" json:"embalase"` // wadah, kertas puyer, kapsul kosong
	Discount    float64            `gorm:"type:numeric(15,2);default:0" json:"discount"`
	TotalAmount float64            `gorm:"type:numeric(15,2);default:0" json:"total_amount"`
	PaymentType string             `gorm:"size:20;default:'TUNAI'" json:"payment_type"` // TUNAI, NON_TUNAI, BPJS, ASURANSI
	Guarantor   string             `gorm:"size:150" json:"guarantor"`                   // nama asuransi / BPJS + no. kartu
	Pharmacist  string             `gorm:"size:150" json:"pharmacist"`                  // apoteker yang menyerahkan
	Notes       string             `gorm:"type:text" json:"notes"`
	Status      string             `gorm:"size:20;default:'SELESAI'" json:"status"` // SELESAI, BATAL
	CreatedBy   uuid.UUID          `gorm:"type:uuid;not null" json:"created_by"`
	Items       []PrescriptionItem `gorm:"foreignKey:PrescriptionID" json:"items,omitempty"`
	Sale        *Sale              `gorm:"foreignKey:SaleID" json:"sale,omitempty"`
	Warehouse   *Warehouse         `gorm:"foreignKey:WarehouseID" json:"warehouse,omitempty"`
	User        *User              `gorm:"foreignKey:CreatedBy" json:"user,omitempty"`
}

// PrescriptionItem: satu baris obat. Baris dengan RNo sama dan IsCompound=true adalah satu racikan.
type PrescriptionItem struct {
	BaseModel
	PrescriptionID uuid.UUID `gorm:"type:uuid;not null;index" json:"prescription_id"`
	RNo            int       `gorm:"not null" json:"r_no"` // R/1, R/2, ...
	IsCompound     bool      `gorm:"default:false" json:"is_compound"`
	CompoundName   string    `gorm:"size:100" json:"compound_name"`                    // mis. "Puyer Batuk Anak"
	CompoundForm   string    `gorm:"size:30" json:"compound_form"`                     // PUYER, KAPSUL, SALEP, SIRUP, KRIM
	CompoundQty    float64   `gorm:"type:numeric(10,2);default:0" json:"compound_qty"` // jumlah bungkus / kapsul
	ProductID      uuid.UUID `gorm:"type:uuid;not null;index" json:"product_id"`
	UnitID         uuid.UUID `gorm:"type:uuid;not null" json:"unit_id"`
	Qty            float64   `gorm:"type:numeric(15,4);not null" json:"qty"`
	UnitPrice      float64   `gorm:"type:numeric(15,2);not null" json:"unit_price"`
	TotalAmount    float64   `gorm:"type:numeric(15,2);default:0" json:"total_amount"`
	Signa          string    `gorm:"size:150" json:"signa"`                     // aturan pakai, mis. 3 dd 1 tab pc
	LabelType      string    `gorm:"size:10;default:'PUTIH'" json:"label_type"` // PUTIH (oral), BIRU (obat luar)
	Product        *Product  `gorm:"foreignKey:ProductID" json:"product,omitempty"`
	Unit           *Unit     `gorm:"foreignKey:UnitID" json:"unit,omitempty"`
}

// CashierShift: buka / tutup shift kasir dengan setoran kas.
type CashierShift struct {
	BaseModel
	CompanyID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"branch_id"`
	UserID       uuid.UUID  `gorm:"type:uuid;not null;index" json:"user_id"`
	ShiftNo      string     `gorm:"size:50;index" json:"shift_no"`
	OpenedAt     time.Time  `gorm:"not null" json:"opened_at"`
	ClosedAt     *time.Time `json:"closed_at"`
	OpeningCash  float64    `gorm:"type:numeric(15,2);default:0" json:"opening_cash"`
	CashSales    float64    `gorm:"type:numeric(15,2);default:0" json:"cash_sales"`
	NonCashSales float64    `gorm:"type:numeric(15,2);default:0" json:"non_cash_sales"`
	TxCount      int        `gorm:"default:0" json:"tx_count"`
	ExpectedCash float64    `gorm:"type:numeric(15,2);default:0" json:"expected_cash"`
	CountedCash  float64    `gorm:"type:numeric(15,2);default:0" json:"counted_cash"`
	Difference   float64    `gorm:"type:numeric(15,2);default:0" json:"difference"`
	DepositedTo  string     `gorm:"size:150" json:"deposited_to"`
	Status       string     `gorm:"size:20;default:'OPEN';index" json:"status"` // OPEN, CLOSED
	Notes        string     `gorm:"type:text" json:"notes"`
	User         *User      `gorm:"foreignKey:UserID" json:"user,omitempty"`
}

// TemperatureLog: pencatatan suhu & kelembapan gudang / chiller (CDOB rantai dingin).
type TemperatureLog struct {
	BaseModel
	CompanyID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"branch_id"`
	WarehouseID uuid.UUID  `gorm:"type:uuid;not null;index" json:"warehouse_id"`
	Area        string     `gorm:"size:30;default:'RUANG'" json:"area"` // RUANG (15-25°C), CHILLER (2-8°C), FREEZER
	RecordedAt  time.Time  `gorm:"not null;index" json:"recorded_at"`
	Temperature float64    `gorm:"type:numeric(5,2)" json:"temperature"`
	Humidity    float64    `gorm:"type:numeric(5,2)" json:"humidity"`
	MinAllowed  float64    `gorm:"type:numeric(5,2)" json:"min_allowed"`
	MaxAllowed  float64    `gorm:"type:numeric(5,2)" json:"max_allowed"`
	OutOfRange  bool       `gorm:"default:false" json:"out_of_range"`
	Action      string     `gorm:"type:text" json:"action"` // tindakan bila menyimpang
	RecordedBy  string     `gorm:"size:100" json:"recorded_by"`
	CreatedBy   uuid.UUID  `gorm:"type:uuid;not null" json:"created_by"`
	Warehouse   *Warehouse `gorm:"foreignKey:WarehouseID" json:"warehouse,omitempty"`
}

// DrugDestruction: Berita Acara Pemusnahan obat (rusak / kedaluwarsa / recall).
// Stok dikurangi lewat Item Keluar yang dibuat otomatis (ItemExitID).
type DrugDestruction struct {
	BaseModel
	CompanyID   uuid.UUID             `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID    uuid.UUID             `gorm:"type:uuid;not null;index" json:"branch_id"`
	WarehouseID uuid.UUID             `gorm:"type:uuid;not null;index" json:"warehouse_id"`
	ItemExitID  *uuid.UUID            `gorm:"type:uuid;index" json:"item_exit_id"`
	DocNo       string                `gorm:"size:50;index;not null" json:"doc_no"`
	Date        time.Time             `gorm:"not null" json:"date"`
	Reason      string                `gorm:"size:30;default:'KEDALUWARSA'" json:"reason"` // KEDALUWARSA, RUSAK, RECALL, LAINNYA
	Method      string                `gorm:"size:100" json:"method"`                      // dibakar, ditanam, dilarutkan, pihak ketiga
	Location    string                `gorm:"size:255" json:"location"`
	Pharmacist  string                `gorm:"size:150" json:"pharmacist"` // APJ / APA
	Witness1    string                `gorm:"size:150" json:"witness1"`
	Witness2    string                `gorm:"size:150" json:"witness2"`
	Notes       string                `gorm:"type:text" json:"notes"`
	TotalValue  float64               `gorm:"type:numeric(15,2);default:0" json:"total_value"`
	CreatedBy   uuid.UUID             `gorm:"type:uuid;not null" json:"created_by"`
	Items       []DrugDestructionItem `gorm:"foreignKey:DestructionID" json:"items,omitempty"`
	Warehouse   *Warehouse            `gorm:"foreignKey:WarehouseID" json:"warehouse,omitempty"`
}

type DrugDestructionItem struct {
	BaseModel
	DestructionID uuid.UUID  `gorm:"type:uuid;not null;index" json:"destruction_id"`
	ProductID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"product_id"`
	BatchNumber   string     `gorm:"size:100" json:"batch_number"`
	ExpiredDate   *time.Time `json:"expired_date"`
	Qty           float64    `gorm:"type:numeric(15,4);not null" json:"qty"`
	UnitCost      float64    `gorm:"type:numeric(15,4);default:0" json:"unit_cost"`
	Product       *Product   `gorm:"foreignKey:ProductID" json:"product,omitempty"`
}
