package models

import (
	"time"

	"github.com/google/uuid"
)

type Category struct {
	BaseModel
	CompanyID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	Code        string     `gorm:"size:30;not null" json:"code"`
	Name        string     `gorm:"size:100;not null" json:"name"`
	Description string     `gorm:"size:255" json:"description"`
	ParentID    *uuid.UUID `gorm:"type:uuid;index" json:"parent_id"`
}

type Brand struct {
	BaseModel
	CompanyID   uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	Code        string    `gorm:"size:30;not null" json:"code"`
	Name        string    `gorm:"size:100;not null" json:"name"`
	Description string    `gorm:"size:255" json:"description"`
}

type Unit struct {
	BaseModel
	CompanyID   uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	Code        string    `gorm:"size:20;not null" json:"code"`
	Name        string    `gorm:"size:50;not null" json:"name"`
	Description string    `gorm:"size:255" json:"description"`
}

type Product struct {
	BaseModel
	CompanyID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	Code          string     `gorm:"size:50;not null;index" json:"code"`
	Barcode       string     `gorm:"size:50;index" json:"barcode"`
	SKU           string     `gorm:"size:100;index" json:"sku"`
	Name          string     `gorm:"size:200;not null;index" json:"name"`
	Type          string     `gorm:"size:30;default:'BARANG';not null" json:"type"` // BARANG, JASA, RAKITAN_PROSES, RAKITAN_NON_PROSES, NON_INVENTORY, BIAYA, VARIAN
	IsSerial      bool       `gorm:"default:false" json:"is_serial"`
	CategoryID    *uuid.UUID `gorm:"type:uuid;index" json:"category_id"`
	SubCategoryID *uuid.UUID `gorm:"type:uuid;index" json:"sub_category_id"`
	BrandID       *uuid.UUID `gorm:"type:uuid;index" json:"brand_id"`
	Rack          string     `gorm:"size:100" json:"rack"`
	BatchNumber   string     `gorm:"size:100;index" json:"batch_number"`
	ExpiredDate   *time.Time `gorm:"index" json:"expired_date"`
	SalesStatus   string     `gorm:"size:30;default:'MASIH_DIJUAL'" json:"sales_status"` // MASIH_DIJUAL, TIDAK_DIJUAL, BISA_BELI_TIDAK_DIJUAL
	MinStock      float64    `gorm:"type:numeric(12,2);default:0" json:"min_stock"`
	MaxStock      float64    `gorm:"type:numeric(12,2);default:0" json:"max_stock"`
	SupplierID    *uuid.UUID `gorm:"type:uuid;index" json:"supplier_id"`
	Description   string     `gorm:"type:text" json:"description"`
	Notes         string     `gorm:"type:text" json:"notes"`
	IsActive      bool       `gorm:"default:true" json:"is_active"`
	UpdatedBy     *uuid.UUID `gorm:"type:uuid" json:"updated_by"`

	// Regulasi Farmasi BPOM & Saluran Distribusi (Apotek vs PBF / RS)
	DistributionChannel  string `gorm:"size:30;default:'ALL';not null" json:"distribution_channel"` // ALL (Apotek & PBF), PBF_ONLY (Hanya PBF/RS), APOTEK_ONLY (Khusus Apotek)
	IsSoldInPharmacy     bool   `gorm:"default:true" json:"is_sold_in_pharmacy"`                    // True jika diizinkan dijual di Apotek retail
	DrugClassification   string `gorm:"size:50;default:'OBAT_KERAS'" json:"drug_classification"`    // OBAT_BEBAS, OBAT_BEBAS_TERBATAS, OBAT_KERAS, PSIKOTROPIKA, NARKOTIKA, PREKURSOR, OOT, OBAT_KHUSUS_RS, ALKES, LAINNYA
	RequiresPrescription bool   `gorm:"not null;default:false" json:"requires_prescription"`        // wajib resep di kasir (narkotika & psikotropika selalu wajib)
	BPOMNumber           string `gorm:"size:100" json:"bpom_number"`                                // Nomor Izin Edar BPOM (NIE)
	DosageForm           string `gorm:"size:30" json:"dosage_form"`                                 // TABLET_KAPSUL, SIRUP, INJEKSI, SALEP, TETES, LAINNYA (penentu rak khusus injeksi / salep)
	StorageLocation      string `gorm:"size:200" json:"storage_location"`                           // Lokasi penyimpanan (gudang, suhu, kondisi)
	RackUnits            any    `gorm:"-" json:"rack_units,omitempty"`                              // daftar item: rak & isi per satuan

	// Tab 2: Satuan dan Harga
	LockPriceOnSale bool       `gorm:"default:false" json:"lock_price_on_sale"`
	PricingType     string     `gorm:"size:30;default:'SATU_HARGA'" json:"pricing_type"` // SATU_HARGA, SATUAN, LEVEL, JUMLAH
	BaseUnitID      *uuid.UUID `gorm:"type:uuid;index" json:"base_unit_id"`
	PurchasePrice   float64    `gorm:"type:numeric(15,2);default:0" json:"purchase_price"`
	MarkupPercent   float64    `gorm:"type:numeric(7,2);default:0" json:"markup_percent"`
	SellingPrice    float64    `gorm:"type:numeric(15,2);default:0" json:"selling_price"`
	Points          float64    `gorm:"type:numeric(10,2);default:0" json:"points"`
	SalesCommission float64    `gorm:"type:numeric(15,2);default:0" json:"sales_commission"`

	// Tab 3: Dimensi Barang
	Weight float64 `gorm:"type:numeric(10,2);default:0" json:"weight"` // gram per satuan terkecil (dasar)
	Length float64 `gorm:"type:numeric(10,2);default:0" json:"length"` // cm
	Width  float64 `gorm:"type:numeric(10,2);default:0" json:"width"`  // cm
	Height float64 `gorm:"type:numeric(10,2);default:0" json:"height"` // cm

	// Tab 5: Akuntansi (Perkiraan Akun)
	CogsAccountID                *uuid.UUID `gorm:"type:uuid;index" json:"cogs_account_id"`
	SalesAccountID               *uuid.UUID `gorm:"type:uuid;index" json:"sales_account_id"`
	ServiceRevenueAccountID      *uuid.UUID `gorm:"type:uuid;index" json:"service_revenue_account_id"`
	InventoryAccountID           *uuid.UUID `gorm:"type:uuid;index" json:"inventory_account_id"`
	NonInventoryExpenseAccountID *uuid.UUID `gorm:"type:uuid;index" json:"non_inventory_expense_account_id"`
	WipInventoryAccountID        *uuid.UUID `gorm:"type:uuid;index" json:"wip_inventory_account_id"`
	AssemblyLaborAccountID       *uuid.UUID `gorm:"type:uuid;index" json:"assembly_labor_account_id"`
	AssemblyOverheadAccountID    *uuid.UUID `gorm:"type:uuid;index" json:"assembly_overhead_account_id"`

	// Tab 7: Share Item
	CanShare         bool       `gorm:"default:false" json:"can_share"`
	ShareLink        string     `gorm:"size:255" json:"share_link"`
	YoutubeVideoID   string     `gorm:"size:100" json:"youtube_video_id"`
	ItemCondition    string     `gorm:"size:20;default:'BARU'" json:"item_condition"` // BARU, BEKAS
	ShareWarehouseID *uuid.UUID `gorm:"type:uuid;index" json:"share_warehouse_id"`
	SubDescription   string     `gorm:"type:text" json:"sub_description"`
	LongDescription  string     `gorm:"type:text" json:"long_description"`

	// Tab 8 & 9: Marketplace & Data Pendukung Pajak
	SyncMarketplace        bool    `gorm:"default:false" json:"sync_marketplace"`
	MarketplaceCode        string  `gorm:"size:100" json:"marketplace_code"`
	TaxType                string  `gorm:"size:50;default:'NON_PAJAK'" json:"tax_type"`
	TaxIncludePercent      float64 `gorm:"type:numeric(7,2);default:0" json:"tax_include_percent"`
	TaxReferenceCode       string  `gorm:"size:10" json:"tax_reference_code"` // Max 5 char DJP
	TaxGoodsServicesOption string  `gorm:"size:100" json:"tax_goods_services_option"`

	Category                *Category        `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
	SubCategory             *Category        `gorm:"foreignKey:SubCategoryID" json:"sub_category,omitempty"`
	Brand                   *Brand           `gorm:"foreignKey:BrandID" json:"brand,omitempty"`
	BaseUnit                *Unit            `gorm:"foreignKey:BaseUnitID" json:"base_unit,omitempty"`
	Supplier                *Supplier        `gorm:"foreignKey:SupplierID" json:"supplier,omitempty"`
	ShareWarehouse          *Warehouse       `gorm:"foreignKey:ShareWarehouseID" json:"share_warehouse,omitempty"`
	CogsAccount             *Account         `gorm:"foreignKey:CogsAccountID" json:"cogs_account,omitempty"`
	SalesAccount            *Account         `gorm:"foreignKey:SalesAccountID" json:"sales_account,omitempty"`
	ServiceRevenueAccount   *Account         `gorm:"foreignKey:ServiceRevenueAccountID" json:"service_revenue_account,omitempty"`
	InventoryAccount        *Account         `gorm:"foreignKey:InventoryAccountID" json:"inventory_account,omitempty"`
	NonInventoryAccount     *Account         `gorm:"foreignKey:NonInventoryExpenseAccountID" json:"non_inventory_account,omitempty"`
	WipAccount              *Account         `gorm:"foreignKey:WipInventoryAccountID" json:"wip_account,omitempty"`
	AssemblyLaborAccount    *Account         `gorm:"foreignKey:AssemblyLaborAccountID" json:"assembly_labor_account,omitempty"`
	AssemblyOverheadAccount *Account         `gorm:"foreignKey:AssemblyOverheadAccountID" json:"assembly_overhead_account,omitempty"`
	Conversions             []UnitConversion `gorm:"foreignKey:ProductID" json:"conversions,omitempty"`
	Prices                  []ProductPrice   `gorm:"foreignKey:ProductID" json:"prices,omitempty"`
	Discounts               []ItemDiscount   `gorm:"foreignKey:ProductID" json:"discounts,omitempty"`
	Images                  []ProductImage   `gorm:"foreignKey:ProductID" json:"images,omitempty"`
	StockBalances           []StockBalance   `gorm:"foreignKey:ProductID" json:"stock_balances,omitempty"`
	Stock                   float64          `gorm:"-" json:"stock"`
	TotalStock              float64          `gorm:"-" json:"total_stock"`
	HeldStock               float64          `gorm:"-" json:"held_stock"`      // ditahan nota di Picker/Checker
	ExpiredStock            float64          `gorm:"-" json:"expired_stock"`   // batch yang sudah lewat ED
	AvailableStock          float64          `gorm:"-" json:"available_stock"` // bisa dijual = stok - ditahan - kedaluwarsa
	AvgCost                 float64          `gorm:"-" json:"avg_cost"`
}

type ItemDiscount struct {
	BaseModel
	ProductID       uuid.UUID  `gorm:"type:uuid;not null;index" json:"product_id"`
	CustomerGroupID *uuid.UUID `gorm:"type:uuid;index" json:"customer_group_id"`
	GroupCode       string     `gorm:"size:50;not null" json:"group_code"`
	Discount1       float64    `gorm:"type:numeric(7,2);default:0" json:"discount_1"`
	Discount2       float64    `gorm:"type:numeric(7,2);default:0" json:"discount_2"`
	Discount3       float64    `gorm:"type:numeric(7,2);default:0" json:"discount_3"`
	Discount4       float64    `gorm:"type:numeric(7,2);default:0" json:"discount_4"`

	CustomerGroup *CustomerGroup `gorm:"foreignKey:CustomerGroupID" json:"customer_group,omitempty"`
}

type ProductImage struct {
	BaseModel
	ProductID  uuid.UUID `gorm:"type:uuid;not null;index" json:"product_id"`
	ImageURL   string    `gorm:"type:text;not null" json:"image_url"`
	OrderIndex int       `gorm:"default:0" json:"order_index"`
	Caption    string    `gorm:"size:255" json:"caption"`
}

type UnitConversion struct {
	BaseModel
	ProductID       uuid.UUID `gorm:"type:uuid;not null;index" json:"product_id"`
	FromUnitID      uuid.UUID `gorm:"type:uuid;not null" json:"from_unit_id"`
	ToUnitID        uuid.UUID `gorm:"type:uuid;not null" json:"to_unit_id"`
	Multiplier      float64   `gorm:"type:numeric(12,4);not null;default:1" json:"multiplier"`
	Barcode         string    `gorm:"size:50" json:"barcode"`
	SKU             string    `gorm:"size:100" json:"sku"`
	Points          float64   `gorm:"type:numeric(10,2);default:0" json:"points"`
	SalesCommission float64   `gorm:"type:numeric(15,2);default:0" json:"sales_commission"`
	PurchasePrice   float64   `gorm:"type:numeric(15,2);default:0" json:"purchase_price"`
	MarkupPercent   float64   `gorm:"type:numeric(7,2);default:0" json:"markup_percent"`
	SellingPrice    float64   `gorm:"type:numeric(15,2);default:0" json:"selling_price"`

	FromUnit *Unit `gorm:"foreignKey:FromUnitID" json:"from_unit,omitempty"`
	ToUnit   *Unit `gorm:"foreignKey:ToUnitID" json:"to_unit,omitempty"`
}

type ProductPrice struct {
	BaseModel
	ProductID       uuid.UUID  `gorm:"type:uuid;not null;index" json:"product_id"`
	UnitID          uuid.UUID  `gorm:"type:uuid;not null" json:"unit_id"`
	CustomerGroupID *uuid.UUID `gorm:"type:uuid;index" json:"customer_group_id"`
	PriceType       string     `gorm:"size:20;default:'SATUAN'" json:"price_type"` // SATUAN, LEVEL, JUMLAH
	TierIndex       int        `gorm:"default:1" json:"tier_index"`                // 1..6 for LEVEL, 1..4 for JUMLAH
	MinQty          float64    `gorm:"type:numeric(12,2);default:1" json:"min_qty"`
	MarkupPercent   float64    `gorm:"type:numeric(7,2);default:0" json:"markup_percent"`
	Price           float64    `gorm:"type:numeric(15,2);not null" json:"price"`

	Unit          *Unit          `gorm:"foreignKey:UnitID" json:"unit,omitempty"`
	CustomerGroup *CustomerGroup `gorm:"foreignKey:CustomerGroupID" json:"customer_group,omitempty"`
}

type CustomerGroup struct {
	BaseModel
	CompanyID       uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	Code            string    `gorm:"size:30;not null" json:"code"`
	Name            string    `gorm:"size:100;not null" json:"name"`
	DiscountPercent float64   `gorm:"type:numeric(5,2);default:0" json:"discount_percent"`
	PriceLevel      int       `gorm:"default:1" json:"price_level"`
}

type Territory struct {
	BaseModel
	CompanyID uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	Code      string    `gorm:"size:30;not null" json:"code"`
	Name      string    `gorm:"size:100;not null" json:"name"`
}

type SubTerritory struct {
	BaseModel
	CompanyID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	TerritoryID *uuid.UUID `gorm:"type:uuid;index" json:"territory_id"`
	Code        string     `gorm:"size:30;not null" json:"code"`
	Name        string     `gorm:"size:100;not null" json:"name"`

	Territory *Territory `gorm:"foreignKey:TerritoryID" json:"territory,omitempty"`
}

type Customer struct {
	BaseModel
	CompanyID         uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	UserID            *uuid.UUID `gorm:"type:uuid;index" json:"user_id"`
	Code              string     `gorm:"size:50;not null;index" json:"code"`
	Name              string     `gorm:"size:150;not null;index" json:"name"`
	CustomerGroupID   *uuid.UUID `gorm:"type:uuid;index" json:"customer_group_id"`
	TerritoryID       *uuid.UUID `gorm:"type:uuid;index" json:"territory_id"`
	SalesRepID        *uuid.UUID `gorm:"type:uuid;index" json:"sales_rep_id"` // sales penanggung jawab
	SalesAssignedAt   *time.Time `json:"sales_assigned_at"`                   // mulai dipegang sales itu (dikunci N bulan)
	SalesReleasedAt   *time.Time `json:"sales_released_at"`                   // lepas otomatis karena tidak dikunjungi: bebas, tidak kembali lewat wilayah
	Phone             string     `gorm:"size:30" json:"phone"`
	Email             string     `gorm:"size:100" json:"email"`
	Address           string     `gorm:"type:text" json:"address"`
	Latitude          *float64   `json:"latitude"` // titik tujuan antar; diisi lewat menu Pengiriman / HP pengantar
	Longitude         *float64   `json:"longitude"`
	City              string     `gorm:"size:100" json:"city"`
	Province          string     `gorm:"size:100" json:"province"`
	ContactPerson     string     `gorm:"size:100" json:"contact_person"`
	TotalOrders       float64    `gorm:"type:numeric(12,2);default:0" json:"total_orders"`
	TotalSpent        float64    `gorm:"type:numeric(15,2);default:0" json:"total_spent"`
	AvgSpent          float64    `gorm:"type:numeric(15,2);default:0" json:"avg_spent"`
	LastVisit         string     `gorm:"size:50" json:"last_visit"`
	Notes             string     `gorm:"type:text" json:"notes"`
	CreditLimit       float64    `gorm:"type:numeric(15,2);default:0" json:"credit_limit"`
	CreditBalance     float64    `gorm:"type:numeric(15,2);default:0" json:"credit_balance"`
	TermOfPaymentDays int        `gorm:"default:0" json:"term_of_payment_days"`
	Points            int64      `gorm:"default:0" json:"points"`
	IsActive          bool       `gorm:"default:true" json:"is_active"`

	// PBF / Farmasi Compliance
	IsPharmacyFacility       bool       `gorm:"default:false" json:"is_pharmacy_facility"`
	PharmacyType             string     `gorm:"size:50;default:'UMUM'" json:"pharmacy_type"` // APOTEK, RUMAH_SAKIT, KLINIK, PBF, TOKO_OBAT, UMUM
	CustomerStatus           string     `gorm:"size:50;default:'Terdaftar'" json:"customer_status"`
	NIB                      string     `gorm:"size:100" json:"nib"`
	OperationalLicenseNumber string     `gorm:"size:100" json:"operational_license_number"`
	NPWP                     string     `gorm:"size:50" json:"npwp"`
	SIANumber                string     `gorm:"size:100" json:"sia_number"`
	SIAExpiryDate            *time.Time `json:"sia_expiry_date"`
	APJName                  string     `gorm:"size:150" json:"apj_name"`
	APJSTRANumber            string     `gorm:"size:100" json:"apj_stra_number"`
	APJSIPANumber            string     `gorm:"size:100" json:"apj_sipa_number"`
	APJSIPAExpiryDate        *time.Time `json:"apj_sipa_expiry_date"`
	APJPhone                 string     `gorm:"size:30" json:"apj_phone"`
	APJEmail                 string     `gorm:"size:100" json:"apj_email"`

	CustomerProfile

	// Verification Status (CDOB BPOM Compliance)
	IsVerified    bool       `gorm:"default:false" json:"is_verified"`
	VerifiedAt    *time.Time `json:"verified_at"`
	VerifiedNotes string     `gorm:"size:255" json:"verified_notes"`
	PendingDocs   int64      `gorm:"-" json:"pending_docs"` // dokumen menunggu diperiksa (hanya di daftar)

	CustomerGroup *CustomerGroup       `gorm:"foreignKey:CustomerGroupID" json:"customer_group,omitempty"`
	Territory     *Territory           `gorm:"foreignKey:TerritoryID" json:"territory,omitempty"`
	SalesRep      *SalesRepresentative `gorm:"foreignKey:SalesRepID" json:"sales_rep,omitempty"`
	User          *User                `gorm:"foreignKey:UserID" json:"user,omitempty"`
}

// CustomerProfile: data kontak, rekening & pajak pelanggan (diisi dari web maupun aplikasi pelanggan).
type CustomerProfile struct {
	Country       string `gorm:"size:100" json:"country"`
	ZipCode       string `gorm:"size:20" json:"zip_code"`
	Fax           string `gorm:"size:50" json:"fax"`
	AccountNumber string `gorm:"size:50" json:"account_number"`
	AccountName   string `gorm:"size:150" json:"account_name"`
	BankName      string `gorm:"size:100" json:"bank_name"`
	NIK           string `gorm:"column:nik;size:30" json:"nik"`
	NITKU         string `gorm:"column:nitku;size:30" json:"nitku"`
	PassportNo    string `gorm:"size:50" json:"passport_no"`
	OtherDocID    string `gorm:"column:other_doc_id;size:100" json:"other_doc_id"`
	TaxName       string `gorm:"size:150" json:"tax_name"`
	TaxEmail      string `gorm:"size:100" json:"tax_email"`
	TaxAddress    string `gorm:"type:text" json:"tax_address"`
	TaxCountry    string `gorm:"size:10" json:"tax_country"`
	TaxDocType    string `gorm:"size:30" json:"tax_doc_type"`
}

type Supplier struct {
	BaseModel
	CompanyID         uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	Code              string    `gorm:"size:50;not null;index" json:"code"`
	Name              string    `gorm:"size:150;not null;index" json:"name"`
	Phone             string    `gorm:"size:50" json:"phone"`
	Email             string    `gorm:"size:100" json:"email"`
	Address           string    `gorm:"type:text" json:"address"`
	City              string    `gorm:"size:100" json:"city"`
	Province          string    `gorm:"size:100" json:"province"`
	ContactPerson     string    `gorm:"size:100" json:"contact_person"`
	Notes             string    `gorm:"type:text" json:"notes"`
	TermOfPaymentDays int       `gorm:"default:0" json:"term_of_payment_days"`
	BankName          string    `gorm:"size:50" json:"bank_name"`
	BankAccount       string    `gorm:"size:50" json:"bank_account"`
	BankHolder        string    `gorm:"size:100" json:"bank_holder"`
	CreditBalance     float64   `gorm:"type:numeric(15,2);default:0" json:"credit_balance"`
	IsActive          bool      `gorm:"default:true" json:"is_active"`

	// PBF Compliance
	IsPBF                 bool       `gorm:"default:false" json:"is_pbf"`
	PBFLicenseNo          string     `gorm:"size:100" json:"pbf_license_no"`
	PBFLicenseExpiryDate  *time.Time `json:"pbf_license_expiry_date"`
	CDOBLicenseNo         string     `gorm:"size:100" json:"cdob_license_no"`
	CDOBLicenseExpiryDate *time.Time `json:"cdob_license_expiry_date"`
	APJName               string     `gorm:"size:150" json:"apj_name"`
	APJSIPANo             string     `gorm:"size:100" json:"apj_sipa_no"`
	APJSIPAExpiryDate     *time.Time `json:"apj_sipa_expiry_date"`
	NPWP                  string     `gorm:"size:50" json:"npwp"`
	PBFType               string     `gorm:"size:50;default:'PBF Pusat'" json:"pbf_type"` // PBF Pusat, PBF Cabang, PAKF
}

type Bank struct {
	BaseModel
	CompanyID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	Code          string     `gorm:"size:30;not null" json:"code"`
	Name          string     `gorm:"size:100;not null" json:"name"`
	AccountNumber string     `gorm:"size:50" json:"account_number"`
	AccountHolder string     `gorm:"size:100" json:"account_holder"`
	BranchName    string     `gorm:"size:100" json:"branch_name"`
	AccountID     *uuid.UUID `gorm:"type:uuid;index" json:"account_id"` // COA link
	IsActive      bool       `gorm:"default:true" json:"is_active"`
}

type SubCategory struct {
	BaseModel
	CompanyID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	CategoryID  *uuid.UUID `gorm:"type:uuid;index" json:"category_id"`
	Code        string     `gorm:"size:30;not null" json:"code"`
	Name        string     `gorm:"size:100;not null" json:"name"`
	Description string     `gorm:"size:255" json:"description"`

	Category *Category `gorm:"foreignKey:CategoryID" json:"category,omitempty"`
}

type Variant struct {
	BaseModel
	CompanyID   uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	Code        string    `gorm:"size:50;not null" json:"code"`
	Name        string    `gorm:"size:100;not null" json:"name"`
	Description string    `gorm:"size:255" json:"description"`
	IsActive    bool      `gorm:"default:true" json:"is_active"`
}

type EMoney struct {
	BaseModel
	CompanyID   uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	Code        string    `gorm:"size:50;not null" json:"code"`
	Name        string    `gorm:"size:100;not null" json:"name"`
	Description string    `gorm:"size:255" json:"description"`
	IsActive    bool      `gorm:"default:true" json:"is_active"`
}

type ShippingFee struct {
	BaseModel
	CompanyID  uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	Expedition string    `gorm:"size:50;not null" json:"expedition"`
	FromCity   string    `gorm:"size:100;not null" json:"from_city"`
	ToCity     string    `gorm:"size:100;not null" json:"to_city"`
	Country    string    `gorm:"size:100;default:'Indonesia'" json:"country"`
	Cost1      float64   `gorm:"type:numeric(15,2);default:0" json:"cost_1"`
	Cost2      float64   `gorm:"type:numeric(15,2);default:0" json:"cost_2"`
	Cost3      float64   `gorm:"type:numeric(15,2);default:0" json:"cost_3"`
	Notes      string    `gorm:"size:255" json:"notes"`
}

type PaymentMethod struct {
	BaseModel
	CompanyID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	Code       string     `gorm:"size:30;not null" json:"code"`
	Name       string     `gorm:"size:100;not null" json:"name"`
	Type       string     `gorm:"size:30;default:'CASH'" json:"type"` // CASH, BANK_TRANSFER, CARD, QRIS, EWALLET
	BankID     *uuid.UUID `gorm:"type:uuid;index" json:"bank_id"`
	FeePercent float64    `gorm:"type:numeric(5,2);default:0" json:"fee_percent"`
	IsActive   bool       `gorm:"default:true" json:"is_active"`

	Bank *Bank `gorm:"foreignKey:BankID" json:"bank,omitempty"`
}

type SalesRepresentative struct {
	BaseModel
	CompanyID      uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	Code           string    `gorm:"size:30;not null" json:"code"`
	Name           string    `gorm:"size:100;not null" json:"name"`
	Address        string    `gorm:"type:text" json:"address"`
	City           string    `gorm:"size:100" json:"city"`
	Province       string    `gorm:"size:100" json:"province"`
	ContactPerson  string    `gorm:"size:100" json:"contact_person"`
	Phone          string    `gorm:"size:30" json:"phone"`
	Email          string    `gorm:"size:100" json:"email"`
	Notes          string    `gorm:"type:text" json:"notes"`
	CommissionRate float64   `gorm:"type:numeric(5,2);default:0" json:"commission_rate"`
	IsActive       bool      `gorm:"default:true" json:"is_active"`
	// Akun login aplikasi HP Sales yang mewakili sales ini (opsional)
	UserID       *uuid.UUID `gorm:"type:uuid;index" json:"user_id"`
	UserInactive bool       `gorm:"-" json:"user_inactive"` // akun dinonaktifkan (resign): tidak ditawarkan di transaksi baru

	// Struktur multi level & insentif
	Level         string     `gorm:"size:20;default:'SALES'" json:"level"` // SALES, SPV, MANAGER
	ParentID      *uuid.UUID `gorm:"type:uuid;index" json:"parent_id"`     // atasan langsung
	TerritoryID   *uuid.UUID `gorm:"type:uuid;index" json:"territory_id"`  // wilayah
	MonthlyTarget float64    `gorm:"type:numeric(15,2);default:0" json:"monthly_target"`
	// CustomRate: pakai tarif khusus orang ini (CommissionRate = tarif sales, OverrideRate = tarif SPV/Manager)
	// alih-alih tarif skema / tingkat target.
	CustomRate   bool    `gorm:"default:false" json:"custom_rate"`
	OverrideRate float64 `gorm:"type:numeric(6,3);default:0" json:"override_rate"`

	Territory *Territory `gorm:"foreignKey:TerritoryID" json:"territory,omitempty"`
}

type PeriodicDiscount struct {
	BaseModel
	CompanyID       uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	Code            string    `gorm:"size:50;not null" json:"code"`
	PeriodType      string    `gorm:"size:50;default:'HARIAN'" json:"period_type"` // HARIAN, BULANAN, EVENT
	IsActive        bool      `gorm:"default:true" json:"is_active"`
	Priority        int       `gorm:"default:1" json:"priority"`
	DiscountPercent float64   `gorm:"type:numeric(5,2);default:0" json:"discount_percent"`
	StartDate       string    `gorm:"size:30" json:"start_date"`
	EndDate         string    `gorm:"size:30" json:"end_date"`
}

type PeriodicPromotion struct {
	BaseModel
	CompanyID   uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	Code        string    `gorm:"size:50;not null" json:"code"`
	PeriodType  string    `gorm:"size:50;default:'HARIAN'" json:"period_type"`
	IsActive    bool      `gorm:"default:true" json:"is_active"`
	Priority    int       `gorm:"default:1" json:"priority"`
	Description string    `gorm:"size:255" json:"description"`
	StartDate   string    `gorm:"size:30" json:"start_date"`
	EndDate     string    `gorm:"size:30" json:"end_date"`
}

type TebusMurahPromotion struct {
	BaseModel
	CompanyID     uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	Code          string    `gorm:"size:50;not null" json:"code"`
	PeriodType    string    `gorm:"size:50;default:'HARIAN'" json:"period_type"`
	IsActive      bool      `gorm:"default:true" json:"is_active"`
	Priority      int       `gorm:"default:1" json:"priority"`
	MinTotalSpent float64   `gorm:"type:numeric(15,2);default:0" json:"min_total_spent"`
	StartDate     string    `gorm:"size:30" json:"start_date"`
	EndDate       string    `gorm:"size:30" json:"end_date"`
	// Item yang boleh ditebus dengan harga khusus bila total belanja >= MinTotalSpent
	ProductID   *uuid.UUID `gorm:"type:uuid;index" json:"product_id"`
	UnitID      *uuid.UUID `gorm:"type:uuid" json:"unit_id"`
	RedeemPrice float64    `gorm:"type:numeric(15,2);default:0" json:"redeem_price"`
	MaxQty      float64    `gorm:"type:numeric(15,4);default:1" json:"max_qty"`

	Product *Product `gorm:"foreignKey:ProductID" json:"product,omitempty"`
	Unit    *Unit    `gorm:"foreignKey:UnitID" json:"unit,omitempty"`
}

type CustomerPointSetting struct {
	BaseModel
	CompanyID              uuid.UUID `gorm:"type:uuid;not null;index;unique" json:"company_id"`
	PointType              string    `gorm:"size:50;default:'TIDAK_MEMAKAI'" json:"point_type"` // TIDAK_MEMAKAI, POTONGAN, TUKAR_HADIAH, POINT_ITEM
	InvoiceMultipleAmount  float64   `gorm:"type:numeric(15,2);default:100000" json:"invoice_multiple_amount"`
	CollectStartDate       string    `gorm:"size:30;default:'2023-01-01'" json:"collect_start_date"`
	CollectEndDate         string    `gorm:"size:30;default:'2026-12-31'" json:"collect_end_date"`
	RedeemStartDate        string    `gorm:"size:30;default:'2023-01-01'" json:"redeem_start_date"`
	RedeemEndDate          string    `gorm:"size:30;default:'2026-12-31'" json:"redeem_end_date"`
	GeneralCustomerName    string    `gorm:"size:100;default:'KASIR'" json:"general_customer_name"`
	NonMemberEarnPoints    bool      `gorm:"default:false" json:"non_member_earn_points"`
	PrintNoteDefault       string    `gorm:"type:text" json:"print_note_default"`
	PointRedeemValue       float64   `gorm:"type:numeric(15,2);default:100" json:"point_redeem_value"`
	PointValidityDays      int       `gorm:"default:30" json:"point_validity_days"`
	ShowClaimButtonInSales bool      `gorm:"default:false" json:"show_claim_button_in_sales"`
	PrintNoteVoucher       string    `gorm:"type:text" json:"print_note_voucher"`
	PrintNoteGift          string    `gorm:"type:text" json:"print_note_gift"`
}

// CustomerPointAdjustment: mutasi point di luar transaksi penjualan.
//
//	OPENING = saldo awal point pelanggan (satu per pelanggan)
//	CLOSING = point hangus karena proses Tutup Point (dikelompokkan per BatchNo)
type CustomerPointAdjustment struct {
	BaseModel
	CompanyID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	CustomerID uuid.UUID  `gorm:"type:uuid;not null;index" json:"customer_id"`
	Date       time.Time  `gorm:"not null;index" json:"date"`
	Type       string     `gorm:"size:20;not null;index" json:"type"`
	Points     float64    `gorm:"type:numeric(15,2);not null;default:0" json:"points"` // + menambah, - mengurangi
	BatchNo    string     `gorm:"size:50;index" json:"batch_no"`
	Notes      string     `gorm:"type:text" json:"notes"`
	CreatedBy  *uuid.UUID `gorm:"type:uuid" json:"created_by"`

	Customer *Customer `gorm:"foreignKey:CustomerID" json:"customer,omitempty"`
}

// SPType: master Jenis Surat Pesanan (BPOM) untuk pembelian & penjualan.
// Code disimpan di purchase_orders.sp_type, sales_orders.customer_sp_type dan sales.customer_sp_type.
type SPType struct {
	BaseModel
	CompanyID          uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	Code               string    `gorm:"size:50;not null" json:"code"`                   // REGULER, OOT, PREKURSOR, ...
	Name               string    `gorm:"size:100;not null" json:"name"`                  // label di dropdown, mis. "SP REGULER"
	DrugClassification string    `gorm:"size:50" json:"drug_classification"`             // filter item saat cari barang; kosong = semua item
	FormTemplate       string    `gorm:"size:30;default:'REGULER'" json:"form_template"` // format cetak SP: REGULER, OOT, PREKURSOR, NARKOTIKA, PSIKOTROPIKA
	ForPurchase        bool      `json:"for_purchase"`
	ForSales           bool      `json:"for_sales"`
	SortOrder          int       `gorm:"default:0" json:"sort_order"`
	Description        string    `gorm:"size:255" json:"description"`
	IsActive           bool      `json:"is_active"`
}
