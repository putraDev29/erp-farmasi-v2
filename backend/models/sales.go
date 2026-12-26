package models

import (
	"time"

	"github.com/google/uuid"
)

type SalesOrder struct {
	BaseModel
	DocWeight
	CompanyID           uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID            uuid.UUID  `gorm:"type:uuid;not null;index" json:"branch_id"`
	WarehouseID         *uuid.UUID `gorm:"type:uuid;index" json:"warehouse_id"`
	CustomerID          uuid.UUID  `gorm:"type:uuid;not null;index" json:"customer_id"`
	SalesRepID          *uuid.UUID `gorm:"type:uuid;index" json:"sales_rep_id"`
	OrderNo             string     `gorm:"size:50;index;not null" json:"order_no"`
	Date                time.Time  `gorm:"not null" json:"date"`
	ExpectedDate        *time.Time `json:"expected_date"`
	Status              string     `gorm:"size:50;default:'PENDING';not null" json:"status"` // PENDING, DIPROSES, DIKIRIM, DITERIMA, SELESAI, BATAL
	ProcessStatus       string     `gorm:"size:100;default:'Belum Proses';not null" json:"process_status"`
	PaymentStatus       string     `gorm:"size:20;default:'UNPAID';not null" json:"payment_status"` // UNPAID, DP, PARTIAL, PAID, TEMPO
	DPAmount            float64    `gorm:"type:numeric(15,2);default:0" json:"dp_amount"`
	CashAccountID       *uuid.UUID `gorm:"type:uuid;index" json:"cash_account_id"`
	Subtotal            float64    `gorm:"type:numeric(15,2);default:0" json:"subtotal"`
	TaxPercent          float64    `gorm:"type:numeric(5,2);default:0" json:"tax_percent"`
	TaxInclude          bool       `gorm:"default:false;not null" json:"tax_include"` // PPN Include: harga sudah termasuk PPN, total tidak ditambah PPN
	TaxAmount           float64    `gorm:"type:numeric(15,2);default:0" json:"tax_amount"`
	Discount            float64    `gorm:"type:numeric(15,2);default:0" json:"discount"`
	DiscountPercent     float64    `gorm:"type:numeric(5,2);default:0" json:"discount_percent"`      // Pot % (potongan 1, dari subtotal)
	NotaDiscountPercent float64    `gorm:"type:numeric(5,2);default:0" json:"nota_discount_percent"` // Pot Nota % (dari subtotal setelah Pot %)
	ShippingFee         float64    `gorm:"type:numeric(15,2);default:0" json:"shipping_fee"`
	TotalAmount         float64    `gorm:"type:numeric(15,2);default:0" json:"total_amount"`
	PaidAmount          float64    `gorm:"type:numeric(15,2);default:0" json:"paid_amount"` // DP / Uang Muka
	RemainingAmount     float64    `gorm:"type:numeric(15,2);default:0" json:"remaining_amount"`
	Notes               string     `gorm:"type:text" json:"notes"`
	// Multichannel & Marketplace Integration
	Type               string `gorm:"size:20;default:'BACKOFFICE';not null" json:"type"` // POS, BACKOFFICE, MARKETPLACE
	Source             string `gorm:"size:50;default:'BACKOFFICE'" json:"source"`        // MARKETPLACE, MOBILE, SHOPEE, TOKOPEDIA, BACKOFFICE
	MarketplaceStore   string `gorm:"size:100" json:"marketplace_store"`                 // Nama Toko / Mobile App
	MarketplaceOrderNo string `gorm:"size:100" json:"marketplace_order_no"`              // No Nota Marketplace / SP Mobile
	// PBF / SP Pemesan Requirements
	CustomerSPNumber   string     `gorm:"size:100" json:"customer_sp_number"`
	CustomerSPDate     *time.Time `json:"customer_sp_date"`
	CustomerSPType     string     `gorm:"size:50;default:'REGULER'" json:"customer_sp_type"`
	CustomerSPSource   string     `gorm:"size:10" json:"customer_sp_source"` // AUTO (dibuat sistem), UPLOAD (diunggah pelanggan), kosong = input ERP
	RejectReason       string     `gorm:"size:255" json:"reject_reason"`     // alasan Admin menolak Order Baru marketplace
	Stage              string     `gorm:"-" json:"stage"`                    // tahap pesanan, lihat salesAppStage
	StageLabel         string     `gorm:"-" json:"stage_label"`
	PBFOriginInvoiceNo string     `gorm:"size:100" json:"pbf_origin_invoice_no"`
	// Pengiriman & Ekspedisi (Sync Delivery)
	DeliveryMethod     string     `gorm:"size:20;default:'DIKIRIM';not null" json:"delivery_method"` // DIKIRIM, DIAMBIL
	DeliveryOrderNo    string     `gorm:"size:100" json:"delivery_order_no"`
	DeliveryTrackingNo string     `gorm:"size:100" json:"delivery_tracking_no"`
	DeliveryCourier    string     `gorm:"size:100" json:"delivery_courier"`
	DeliveryDate       *time.Time `json:"delivery_date"`
	ReceivedDate       *time.Time `json:"received_date"`
	ReceivedBy         string     `gorm:"size:100" json:"received_by"`
	// Cetak Faktur (Continuous Form Dot Matrix)
	IsPrinted  bool       `gorm:"default:false;not null" json:"is_printed"`
	PrintCount int        `gorm:"default:0;not null" json:"print_count"`
	PrintedAt  *time.Time `json:"printed_at"`
	PrintedBy  *uuid.UUID `gorm:"type:uuid" json:"printed_by"`
	// Faktur Penjualan (Converted Invoice Link)
	SaleInvoiceID *uuid.UUID `gorm:"type:uuid;index" json:"sale_invoice_id"`
	// ID SO lain (pisah koma) yang pengirimannya digabung; dijalankan saat SO diproses
	MergeOrderIDs string `gorm:"type:text" json:"merge_order_ids"`
	// Persetujuan & Pengiriman Log
	AdminApprovedAt    *time.Time       `json:"admin_approved_at"`
	AdminApprovedBy    *uuid.UUID       `gorm:"type:uuid" json:"admin_approved_by"`
	WarehouseShippedAt *time.Time       `json:"warehouse_shipped_at"`
	WarehouseShippedBy *uuid.UUID       `gorm:"type:uuid" json:"warehouse_shipped_by"`
	ReceivedProofURL   string           `gorm:"size:255" json:"received_proof_url"`
	ComputerName       string           `gorm:"size:100;default:'ISB-SEWA11-S-NB'" json:"computer_name"`
	CreatedBy          uuid.UUID        `gorm:"type:uuid;not null" json:"created_by"`
	UpdatedBy          *uuid.UUID       `gorm:"type:uuid" json:"updated_by"`
	Items              []SalesOrderItem `gorm:"foreignKey:SalesOrderID" json:"items,omitempty"`

	Warehouse        *Warehouse           `gorm:"foreignKey:WarehouseID" json:"warehouse,omitempty"`
	Customer         *Customer            `gorm:"foreignKey:CustomerID" json:"customer,omitempty"`
	SalesRep         *SalesRepresentative `gorm:"foreignKey:SalesRepID" json:"sales_rep,omitempty"`
	Sale             *Sale                `gorm:"foreignKey:SaleInvoiceID;-:migration" json:"sale,omitempty"`
	User             *User                `gorm:"foreignKey:CreatedBy" json:"user,omitempty"`
	Modifier         *User                `gorm:"foreignKey:UpdatedBy" json:"modifier,omitempty"`
	AdminApprover    *User                `gorm:"foreignKey:AdminApprovedBy" json:"admin_approver,omitempty"`
	WarehouseShipper *User                `gorm:"foreignKey:WarehouseShippedBy" json:"warehouse_shipper,omitempty"`
}

type SalesOrderItem struct {
	BaseModel
	SalesOrderID uuid.UUID  `gorm:"type:uuid;not null;index" json:"sales_order_id"`
	ProductID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"product_id"`
	UnitID       uuid.UUID  `gorm:"type:uuid;not null" json:"unit_id"`
	Qty          float64    `gorm:"type:numeric(15,4);not null" json:"qty"`
	DeliveredQty float64    `gorm:"type:numeric(15,4);default:0" json:"delivered_qty"`
	UnitPrice    float64    `gorm:"type:numeric(15,2);not null" json:"unit_price"`
	Discount     float64    `gorm:"type:numeric(15,2);default:0" json:"discount"`
	TotalAmount  float64    `gorm:"type:numeric(15,2);not null" json:"total_amount"`
	BatchNumber  string     `gorm:"size:100" json:"batch_number"`
	ExpiredDate  *time.Time `json:"expired_date"`
	UnitWeight   float64    `gorm:"type:numeric(15,4);not null;default:0" json:"unit_weight"` // gram per 1 satuan transaksi, 0 = belum diisi

	Product *Product `gorm:"foreignKey:ProductID" json:"product,omitempty"`
	Unit    *Unit    `gorm:"foreignKey:UnitID" json:"unit,omitempty"`
}

type Sale struct {
	BaseModel
	DocWeight
	CompanyID           uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID            uuid.UUID  `gorm:"type:uuid;not null;index" json:"branch_id"`
	WarehouseID         uuid.UUID  `gorm:"type:uuid;not null;index" json:"warehouse_id"`
	CustomerID          uuid.UUID  `gorm:"type:uuid;not null;index" json:"customer_id"`
	SalesOrderID        *uuid.UUID `gorm:"type:uuid;index" json:"sales_order_id"`
	SalesRepID          *uuid.UUID `gorm:"type:uuid;index" json:"sales_rep_id"`
	InvoiceNo           string     `gorm:"size:50;index;not null" json:"invoice_no"`
	Date                time.Time  `gorm:"not null" json:"date"`
	DueDate             time.Time  `gorm:"not null" json:"due_date"`
	Type                string     `gorm:"size:20;default:'POS';not null" json:"type"`            // POS, BACKOFFICE, MARKETPLACE
	Channel             string     `gorm:"size:20;index" json:"channel"`                          // KASIR = dibuat dari menu Kasir; kosong = Faktur Penjualan
	Status              string     `gorm:"size:50;default:'POSTED';not null" json:"status"`       // DRAFT, POSTED, CANCELLED, MENUNGGU_PENGIRIMAN, DIKIRIM, SELESAI
	PaymentStatus       string     `gorm:"size:20;default:'PAID';not null" json:"payment_status"` // UNPAID, PARTIAL, PAID
	Subtotal            float64    `gorm:"type:numeric(15,2);default:0" json:"subtotal"`
	TaxPercent          float64    `gorm:"type:numeric(5,2);default:0" json:"tax_percent"`
	TaxInclude          bool       `gorm:"default:false;not null" json:"tax_include"` // PPN Include: harga sudah termasuk PPN, total tidak ditambah PPN
	TaxAmount           float64    `gorm:"type:numeric(15,2);default:0" json:"tax_amount"`
	Discount            float64    `gorm:"type:numeric(15,2);default:0" json:"discount"`
	DiscountPercent     float64    `gorm:"type:numeric(5,2);default:0" json:"discount_percent"`      // Pot % (potongan 1, dari subtotal)
	NotaDiscountPercent float64    `gorm:"type:numeric(5,2);default:0" json:"nota_discount_percent"` // Pot Nota % (dari subtotal setelah Pot %)
	ShippingFee         float64    `gorm:"type:numeric(15,2);default:0" json:"shipping_fee"`
	TotalAmount         float64    `gorm:"type:numeric(15,2);default:0" json:"total_amount"`
	PaidAmount          float64    `gorm:"type:numeric(15,2);default:0" json:"paid_amount"`
	ChangeAmount        float64    `gorm:"type:numeric(15,2);default:0" json:"change_amount"`
	RemainingAmount     float64    `gorm:"type:numeric(15,2);default:0" json:"remaining_amount"`
	IsOpening           bool       `gorm:"default:false;not null" json:"is_opening"` // saldo awal piutang, bukan penjualan (opening_debt.go)
	Notes               string     `gorm:"type:text" json:"notes"`
	// Promosi & Point Pelanggan (sudah termasuk di dalam Discount)
	PromoCode      string  `gorm:"size:50" json:"promo_code"`                           // kode Diskon Periode yang dipakai
	PromoPercent   float64 `gorm:"type:numeric(5,2);default:0" json:"promo_percent"`    // persen Diskon Periode
	PromoDiscount  float64 `gorm:"type:numeric(15,2);default:0" json:"promo_discount"`  // nilai Diskon Periode
	PointsEarned   float64 `gorm:"type:numeric(15,2);default:0" json:"points_earned"`   // point didapat dari transaksi ini
	PointsRedeemed float64 `gorm:"type:numeric(15,2);default:0" json:"points_redeemed"` // point yang ditukar
	PointDiscount  float64 `gorm:"type:numeric(15,2);default:0" json:"point_discount"`  // nilai potongan dari tukar point
	// PBF / Penjualan Farmasi Requirements
	CustomerSPNumber   string     `gorm:"size:100" json:"customer_sp_number"`
	CustomerSPDate     *time.Time `json:"customer_sp_date"`
	CustomerSPType     string     `gorm:"size:50;default:'REGULER'" json:"customer_sp_type"`
	PBFOriginInvoiceNo string     `gorm:"size:100" json:"pbf_origin_invoice_no"`
	OriginPurchaseID   *uuid.UUID `gorm:"type:uuid;index" json:"origin_purchase_id"`
	TaxInvoiceNo       string     `gorm:"size:100" json:"tax_invoice_no"`
	DeliveryMethod     string     `gorm:"size:20;default:'DIKIRIM';not null" json:"delivery_method"` // DIKIRIM, DIAMBIL
	DeliveryOrderNo    string     `gorm:"size:100" json:"delivery_order_no"`
	DeliveryCourier    string     `gorm:"size:100" json:"delivery_courier"`
	DeliveryDate       *time.Time `json:"delivery_date"`
	WarehouseNotes     string     `gorm:"type:text" json:"warehouse_notes"`
	AdminNotes         string     `gorm:"type:text" json:"admin_notes"`
	ReceivedProofURL   string     `gorm:"size:255" json:"received_proof_url"`
	ReceivedDate       *time.Time `json:"received_date"`
	ReceivedBy         string     `gorm:"size:100" json:"received_by"`
	AdminApprovedAt    *time.Time `json:"admin_approved_at"`
	AdminApprovedBy    *uuid.UUID `gorm:"type:uuid" json:"admin_approved_by"`
	WarehouseShippedAt *time.Time `json:"warehouse_shipped_at"`
	WarehouseShippedBy *uuid.UUID `gorm:"type:uuid" json:"warehouse_shipped_by"`
	// Alur Picking & Pengecekan PBF (HP picker & checker). Kosong = faktur lama / tidak lewat alur ini.
	// MENUNGGU_PICKING → PICKING → MENUNGGU_CEK → CEK → SIAP_KIRIM; PERLU_REVISI bila stok kurang saat picking.
	FulfillmentStatus      string     `gorm:"size:20;index" json:"fulfillment_status"`
	PickerID               *uuid.UUID `gorm:"type:uuid;index" json:"picker_id"`
	PickerName             string     `gorm:"size:100" json:"picker_name"`
	PickStartedAt          *time.Time `json:"pick_started_at"`
	PickedAt               *time.Time `json:"picked_at"`
	DeliveryStartAt        *time.Time `gorm:"-" json:"delivery_start_at"` // mulai pengiriman (lihat deliveryTimeSQL)
	DeliveryEndAt          *time.Time `gorm:"-" json:"delivery_end_at"`   // pengiriman selesai
	CheckerSentAt          *time.Time `gorm:"-" json:"checker_sent_at"`   // checker menyerahkan nota ke Pengiriman (fillSaleTimes)
	IsRevised              bool       `gorm:"-" json:"is_revised"`        // diisi di daftar: faktur punya KETERANGAN REVISI
	CheckerID              *uuid.UUID `gorm:"type:uuid;index" json:"checker_id"`
	CheckerName            string     `gorm:"size:100" json:"checker_name"`
	CheckStartedAt         *time.Time `json:"check_started_at"`
	CheckedAt              *time.Time `json:"checked_at"`
	FulfillmentNote        string     `gorm:"type:text" json:"fulfillment_note"`
	FulfillmentCashAccount string     `gorm:"size:20" json:"-"` // akun kas/bank pembayaran awal, dipakai saat jurnal dibukukan
	PickOverdueNotifiedAt  *time.Time `json:"-"`                // peringatan "picking lewat batas waktu" sudah dikirim ke Admin
	// Penugasan langsung oleh Admin (opsional). Tidak diambil dalam batas menit → kembali ke antrian umum.
	AssignedPickerID    *uuid.UUID `gorm:"type:uuid;index" json:"assigned_picker_id"`
	AssignedPickerName  string     `gorm:"size:100" json:"assigned_picker_name"`
	AssignedAt          *time.Time `json:"assigned_at"`
	PrintWarnNotifiedAt *time.Time `json:"-"` // peringatan "lulus cek tapi faktur belum dicetak" sudah dikirim
	ClaimWarnNotifiedAt *time.Time `json:"-"` // peringatan "nota belum diambil picker" sudah dikirim
	// Pengiriman: jenis kirim (label & laporan) dan grup kirim gabungan
	DeliveryType  string     `gorm:"size:20" json:"delivery_type"` // DIAMBIL, SOPIR, EKSPEDISI (nota lama: APOTEK, RS)
	ShipGroupID   *uuid.UUID `gorm:"type:uuid;index" json:"ship_group_id"`
	ReactivatedAt *time.Time `json:"reactivated_at"` // faktur batal diaktifkan kembali dari SO; riwayat sebelum waktu ini milik proses lama
	// Cetak Faktur (Hanya Boleh 1 Kali)
	IsPrinted    bool          `gorm:"default:false;not null" json:"is_printed"`
	PrintCount   int           `gorm:"default:0;not null" json:"print_count"`
	PrintedAt    *time.Time    `json:"printed_at"`
	PrintedBy    *uuid.UUID    `gorm:"type:uuid" json:"printed_by"`
	ComputerName string        `gorm:"size:100;default:'ISB-SEWA11-S-NB'" json:"computer_name"`
	CreatedBy    uuid.UUID     `gorm:"type:uuid;not null" json:"created_by"`
	UpdatedBy    *uuid.UUID    `gorm:"type:uuid" json:"updated_by"`
	Items        []SaleItem    `gorm:"foreignKey:SaleID" json:"items,omitempty"`
	Payments     []SalePayment `gorm:"foreignKey:SaleID" json:"payments,omitempty"`

	Warehouse        *Warehouse           `gorm:"foreignKey:WarehouseID" json:"warehouse,omitempty"`
	Customer         *Customer            `gorm:"foreignKey:CustomerID" json:"customer,omitempty"`
	OriginPurchase   *Purchase            `gorm:"foreignKey:OriginPurchaseID" json:"origin_purchase,omitempty"`
	SalesRep         *SalesRepresentative `gorm:"foreignKey:SalesRepID" json:"sales_rep,omitempty"`
	SalesOrder       *SalesOrder          `gorm:"foreignKey:SalesOrderID" json:"sales_order,omitempty"`
	User             *User                `gorm:"foreignKey:CreatedBy" json:"user,omitempty"`
	Modifier         *User                `gorm:"foreignKey:UpdatedBy" json:"modifier,omitempty"`
	AdminApprover    *User                `gorm:"foreignKey:AdminApprovedBy" json:"admin_approver,omitempty"`
	WarehouseShipper *User                `gorm:"foreignKey:WarehouseShippedBy" json:"warehouse_shipper,omitempty"`
}

type SaleItem struct {
	BaseModel
	SaleID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"sale_id"`
	ProductID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"product_id"`
	UnitID      uuid.UUID  `gorm:"type:uuid;not null" json:"unit_id"`
	Qty         float64    `gorm:"type:numeric(15,4);not null" json:"qty"`
	UnitPrice   float64    `gorm:"type:numeric(15,2);not null" json:"unit_price"`
	CostPrice   float64    `gorm:"type:numeric(15,4);default:0" json:"cost_price"`
	Discount    float64    `gorm:"type:numeric(15,2);default:0" json:"discount"`
	TotalAmount float64    `gorm:"type:numeric(15,2);not null" json:"total_amount"`
	BatchNumber string     `gorm:"size:100" json:"batch_number"`
	ExpiredDate *time.Time `json:"expired_date"`
	// Item hasil promo Tebus Murah (harga mengikuti harga tebus)
	TebusMurahID *uuid.UUID `gorm:"type:uuid;index" json:"tebus_murah_id"`
	// Hasil pengecekan per item oleh checker: DITOLAK = picker wajib membetulkan item ini saja
	CheckStatus string  `gorm:"size:10" json:"check_status"`
	CheckNote   string  `gorm:"type:text" json:"check_note"`
	UnitWeight  float64 `gorm:"type:numeric(15,4);not null;default:0" json:"unit_weight"` // gram per 1 satuan transaksi, 0 = belum diisi

	Product *Product `gorm:"foreignKey:ProductID" json:"product,omitempty"`
	Unit    *Unit    `gorm:"foreignKey:UnitID" json:"unit,omitempty"`
}

// SalePick = satu hasil scan (barcode obat + barcode ED) per baris nota.
// Stage PICK diisi picker saat mengambil barang, CHECK diisi checker saat memeriksa.
// Qty dalam satuan baris nota; BaseQty dalam satuan dasar (untuk stok batch).
type SalePick struct {
	BaseModel
	SaleID         uuid.UUID  `gorm:"type:uuid;not null;index" json:"sale_id"`
	SaleItemID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"sale_item_id"`
	ProductID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"product_id"`
	Stage          string     `gorm:"size:10;not null;index" json:"stage"` // PICK, CHECK
	BatchNumber    string     `gorm:"size:100;not null" json:"batch_number"`
	ExpiredDate    *time.Time `json:"expired_date"`
	Qty            float64    `gorm:"type:numeric(15,4);not null" json:"qty"`
	BaseQty        float64    `gorm:"type:numeric(15,4);not null" json:"base_qty"`
	ProductBarcode string     `gorm:"size:100" json:"product_barcode"`
	ExpiryBarcode  string     `gorm:"size:150" json:"expiry_barcode"`
	UserID         uuid.UUID  `gorm:"type:uuid;not null" json:"user_id"`
	UserName       string     `gorm:"size:100" json:"user_name"`
}

type SalePayment struct {
	BaseModel
	SaleID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"sale_id"`
	Method      string     `gorm:"size:50;not null" json:"method"` // CASH, CARD, EMONEY, QRIS, BANK_TRANSFER
	BankID      *uuid.UUID `gorm:"type:uuid;index" json:"bank_id"`
	EMoneyID    *uuid.UUID `gorm:"column:e_money_id;type:uuid;index" json:"e_money_id"` // e-money / QRIS (master E-Money)
	AccountID   *uuid.UUID `gorm:"type:uuid;index" json:"account_id"`                   // akun kas/bank penerima pembayaran ini
	Amount      float64    `gorm:"type:numeric(15,2);not null" json:"amount"`
	ReferenceNo string     `gorm:"size:100" json:"reference_no"`

	Bank   *Bank   `gorm:"foreignKey:BankID" json:"bank,omitempty"`
	EMoney *EMoney `gorm:"foreignKey:EMoneyID" json:"e_money,omitempty"`
}

type SalesReturn struct {
	BaseModel
	DocWeight
	CompanyID          uuid.UUID         `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID           uuid.UUID         `gorm:"type:uuid;not null;index" json:"branch_id"`
	WarehouseID        uuid.UUID         `gorm:"type:uuid;not null;index" json:"warehouse_id"`
	CustomerID         uuid.UUID         `gorm:"type:uuid;not null;index" json:"customer_id"`
	SalesRepID         *uuid.UUID        `gorm:"type:uuid;index" json:"sales_rep_id"`
	SaleID             *uuid.UUID        `gorm:"type:uuid;index" json:"sale_id"`
	ReturnNo           string            `gorm:"size:50;index;not null" json:"return_no"`
	Date               time.Time         `gorm:"not null" json:"date"`
	ReturnMode         string            `gorm:"size:20;default:'MODE_1'" json:"return_mode"`               // MODE_1 or MODE_2
	DeliveryMethod     string            `gorm:"size:20;default:'DIAMBIL';not null" json:"delivery_method"` // DIAMBIL, DIKIRIM
	ShippingCourier    string            `gorm:"size:100" json:"shipping_courier"`
	ShippingTrackingNo string            `gorm:"size:100" json:"shipping_tracking_no"`
	ShippingNotes      string            `gorm:"type:text" json:"shipping_notes"`
	TaxType            string            `gorm:"size:20;default:'NON'" json:"tax_type"`
	TaxPercent         float64           `gorm:"type:numeric(5,2);default:0" json:"tax_percent"`
	OtherCost          float64           `gorm:"type:numeric(15,2);default:0" json:"other_cost"`
	Discount           float64           `gorm:"type:numeric(15,2);default:0" json:"discount"`
	ComputerName       string            `gorm:"size:100;default:'KOMPUTER-01'" json:"computer_name"`
	Status             string            `gorm:"size:30;default:'DRAFT';not null;index" json:"status"` // DRAFT, VERIFIKASI_GUDANG, DISETUJUI_ADMIN, BARANG_DITERIMA, SELESAI, DITOLAK
	TotalAmount        float64           `gorm:"type:numeric(15,2);default:0" json:"total_amount"`
	Reason             string            `gorm:"type:text" json:"reason"`
	CreatedBy          uuid.UUID         `gorm:"type:uuid;not null" json:"created_by"`
	UpdatedBy          *uuid.UUID        `gorm:"type:uuid" json:"updated_by"`
	Items              []SalesReturnItem `gorm:"foreignKey:SalesReturnID" json:"items,omitempty"`

	// Verifikasi Fisik Gudang
	WarehouseVerifiedAt *time.Time `json:"warehouse_verified_at"`
	WarehouseVerifiedBy *uuid.UUID `gorm:"type:uuid" json:"warehouse_verified_by"`
	WarehouseNotes      string     `gorm:"type:text" json:"warehouse_notes"`

	// Persetujuan Admin / Apoteker
	AdminApprovedAt *time.Time `json:"admin_approved_at"`
	AdminApprovedBy *uuid.UUID `gorm:"type:uuid" json:"admin_approved_by"`
	AdminNotes      string     `gorm:"type:text" json:"admin_notes"`
	RejectReason    string     `gorm:"type:text" json:"reject_reason"`

	// Restock Masuk Gudang (Kondisi Baik)
	IsStockRestocked bool       `gorm:"default:false;not null" json:"is_stock_restocked"`
	RestockedAt      *time.Time `json:"restocked_at"`
	RestockedBy      *uuid.UUID `gorm:"type:uuid" json:"restocked_by"`

	// Finalisasi & Penyelesaian Keuangan
	SettlementStatus    string     `gorm:"size:20;default:'PENDING';index" json:"settlement_status"` // PENDING, SETTLED
	SettlementType      string     `gorm:"size:50" json:"settlement_type"`                           // POTONG_PIUTANG, KREDIT_PELANGGAN, KAS_PENGEMBALIAN, KEMBALI_DANA_KAS
	SettledSaleID       *uuid.UUID `gorm:"type:uuid;index" json:"settled_sale_id"`
	SettledAt           *time.Time `json:"settled_at"`
	SettledBy           *uuid.UUID `gorm:"type:uuid" json:"settled_by"`
	CashAccountID       *uuid.UUID `gorm:"type:uuid;index" json:"cash_account_id"`
	DebtDeductionAmount float64    `gorm:"type:numeric(15,2);default:0" json:"debt_deduction_amount"` // Potong Piutang
	CreditBalanceAmount float64    `gorm:"type:numeric(15,2);default:0" json:"credit_balance_amount"` // Kredit / Deposit Pelanggan
	RefundAmount        float64    `gorm:"type:numeric(15,2);default:0" json:"refund_amount"`         // Kas Refund
	CustomerPaymentID   *uuid.UUID `gorm:"type:uuid;index" json:"customer_payment_id"`                // Transaksi Bayar Piutang yang menyelesaikan retur ini
	// Sisa nilai retur yang belum dipakai potong piutang / kas (dihitung, tidak disimpan)
	SettleRemaining float64 `gorm:"-" json:"settle_remaining"`
	// Nilai retur yang dipakai pada satu transaksi Bayar Piutang (hanya di detail pembayaran)
	AmountInPayment float64 `gorm:"-" json:"amount_in_payment,omitempty"`
	// Nilai yang diselesaikan pada pemanggilan settle terakhir (internal)
	SettledNow       float64    `gorm:"-" json:"-"`
	IsJournalCreated bool       `gorm:"default:false" json:"is_journal_created"`
	FinalizedAt      *time.Time `json:"finalized_at"`
	FinalizedBy      *uuid.UUID `gorm:"type:uuid" json:"finalized_by"`

	Sale              *Sale                  `gorm:"foreignKey:SaleID" json:"sale,omitempty"`
	Customer          *Customer              `gorm:"foreignKey:CustomerID" json:"customer,omitempty"`
	SalesRep          *SalesRepresentative   `gorm:"foreignKey:SalesRepID" json:"sales_rep,omitempty"`
	Warehouse         *Warehouse             `gorm:"foreignKey:WarehouseID" json:"warehouse,omitempty"`
	User              *User                  `gorm:"foreignKey:CreatedBy" json:"user,omitempty"`
	Modifier          *User                  `gorm:"foreignKey:UpdatedBy" json:"modifier,omitempty"`
	WarehouseVerifier *User                  `gorm:"foreignKey:WarehouseVerifiedBy" json:"warehouse_verifier,omitempty"`
	AdminApprover     *User                  `gorm:"foreignKey:AdminApprovedBy" json:"admin_approver,omitempty"`
	Finalizer         *User                  `gorm:"foreignKey:FinalizedBy" json:"finalizer,omitempty"`
	StatusLogs        []SalesReturnStatusLog `gorm:"foreignKey:SalesReturnID" json:"status_logs,omitempty"`

	// Rincian faktur piutang yang dipotong retur ini & transaksi Bayar Piutang-nya (hanya untuk tampilan detail)
	DebtCuts        []SalesReturnDebtCut `gorm:"foreignKey:SalesReturnID" json:"debt_cuts,omitempty"`
	CustomerPayment *CustomerPayment     `gorm:"foreignKey:CustomerPaymentID" json:"customer_payment,omitempty"`
	CashAccount     *Account             `gorm:"foreignKey:CashAccountID" json:"cash_account,omitempty"`
	SettledSale     *Sale                `gorm:"-" json:"settled_sale,omitempty"` // diisi manual di detail retur
}

type SalesReturnItem struct {
	BaseModel
	SalesReturnID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"sales_return_id"`
	ProductID         uuid.UUID  `gorm:"type:uuid;not null;index" json:"product_id"`
	UnitID            uuid.UUID  `gorm:"type:uuid;not null" json:"unit_id"`
	OriginalInvoiceNo string     `gorm:"size:100" json:"original_invoice_no"`
	Brand             string     `gorm:"size:100" json:"brand"`
	SoldQty           float64    `gorm:"type:numeric(15,4);default:0" json:"sold_qty"`
	SoldUnit          string     `gorm:"size:50" json:"sold_unit"`
	Qty               float64    `gorm:"type:numeric(15,4);not null" json:"qty"`
	UnitPrice         float64    `gorm:"type:numeric(15,2);not null" json:"unit_price"`
	DiscountPercent   float64    `gorm:"type:numeric(5,2);default:0" json:"discount_percent"`
	TotalAmount       float64    `gorm:"type:numeric(15,2);not null" json:"total_amount"`
	BatchNumber       string     `gorm:"size:100" json:"batch_number"`
	ExpiredDate       *time.Time `json:"expired_date"`
	Condition         string     `gorm:"size:50;default:'BAIK'" json:"condition"` // BAIK, RUSAK
	Reason            string     `gorm:"type:text" json:"reason"`
	AcceptedQty       float64    `gorm:"type:numeric(15,4);default:0" json:"accepted_qty"`
	RejectedQty       float64    `gorm:"type:numeric(15,4);default:0" json:"rejected_qty"`
	UnitWeight        float64    `gorm:"type:numeric(15,4);not null;default:0" json:"unit_weight"` // gram per 1 satuan transaksi, 0 = belum diisi

	Product *Product `gorm:"foreignKey:ProductID" json:"product,omitempty"`
	Unit    *Unit    `gorm:"foreignKey:UnitID" json:"unit,omitempty"`

	SourceInvoice *ReturnSourceInvoice `gorm:"-" json:"source_invoice,omitempty"`
}

// SalesReturnDebtCut mencatat bagian nilai retur penjualan yang memotong satu faktur piutang.
// Satu retur (POTONG_PIUTANG) bisa dibagi ke beberapa faktur.
type SalesReturnDebtCut struct {
	BaseModel
	CompanyID         uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	SalesReturnID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"sales_return_id"`
	SaleID            uuid.UUID  `gorm:"type:uuid;not null;index" json:"sale_id"`
	Amount            float64    `gorm:"type:numeric(15,2);default:0" json:"amount"`
	CustomerPaymentID *uuid.UUID `gorm:"type:uuid;index" json:"customer_payment_id"`

	Sale      *Sale  `gorm:"foreignKey:SaleID" json:"sale,omitempty"`
	PaymentNo string `gorm:"-" json:"payment_no,omitempty"` // diisi di detail retur
}

type SalesReturnStatusLog struct {
	BaseModel
	SalesReturnID uuid.UUID `gorm:"type:uuid;not null;index" json:"sales_return_id"`
	Status        string    `gorm:"size:50;not null" json:"status"`
	Action        string    `gorm:"size:100;not null" json:"action"`
	Notes         string    `gorm:"type:text" json:"notes"`
	UserID        uuid.UUID `gorm:"type:uuid;not null" json:"user_id"`

	User *User `gorm:"foreignKey:UserID" json:"user,omitempty"`
}

type CustomerPayment struct {
	BaseModel
	CompanyID      uuid.UUID               `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID       uuid.UUID               `gorm:"type:uuid;not null;index" json:"branch_id"`
	CustomerID     uuid.UUID               `gorm:"type:uuid;not null;index" json:"customer_id"`
	PaymentNo      string                  `gorm:"size:50;index;not null" json:"payment_no"`
	Date           time.Time               `gorm:"not null" json:"date"`
	BankID         *uuid.UUID              `gorm:"type:uuid;index" json:"bank_id"`
	AccountID      *uuid.UUID              `gorm:"type:uuid;index" json:"account_id"`
	PaymentMethod  string                  `gorm:"size:50;not null" json:"payment_method"`
	BGCheckNo      string                  `gorm:"size:100" json:"bg_check_no"`
	BGCheckDueDate *time.Time              `json:"bg_check_due_date"`
	IsCleared      bool                    `gorm:"default:false" json:"is_cleared"`
	ClearedDate    *time.Time              `json:"cleared_date"`
	CheckStatus    string                  `gorm:"size:20;default:''" json:"check_status"` // '' / BATAL (BG ditolak, pembayaran sudah dibalik)
	TotalAmount    float64                 `gorm:"type:numeric(15,2);not null" json:"total_amount"`
	TotalDiscount  float64                 `gorm:"type:numeric(15,2);default:0" json:"total_discount"`
	TotalReturn    float64                 `gorm:"type:numeric(15,2);default:0" json:"total_return"` // Nilai retur yang ikut diselesaikan (potong piutang / kas keluar)
	Notes          string                  `gorm:"type:text" json:"notes"`
	CreatedBy      uuid.UUID               `gorm:"type:uuid;not null" json:"created_by"`
	UpdatedBy      *uuid.UUID              `gorm:"type:uuid" json:"updated_by"`
	Details        []CustomerPaymentDetail `gorm:"foreignKey:CustomerPaymentID" json:"details,omitempty"`
	Returns        []SalesReturn           `gorm:"foreignKey:CustomerPaymentID" json:"returns,omitempty"`

	Customer *Customer `gorm:"foreignKey:CustomerID" json:"customer,omitempty"`
	Bank     *Bank     `gorm:"foreignKey:BankID" json:"bank,omitempty"`
	User     *User     `gorm:"foreignKey:CreatedBy" json:"user,omitempty"`
	Modifier *User     `gorm:"foreignKey:UpdatedBy" json:"modifier,omitempty"`
}

type CustomerPaymentDetail struct {
	BaseModel
	CustomerPaymentID uuid.UUID  `gorm:"type:uuid;not null;index" json:"customer_payment_id"`
	SaleID            *uuid.UUID `gorm:"type:uuid;index" json:"sale_id"`
	SalesOrderID      *uuid.UUID `gorm:"type:uuid;index" json:"sales_order_id"`
	AmountPaid        float64    `gorm:"type:numeric(15,2);not null" json:"amount_paid"`
	Discount          float64    `gorm:"type:numeric(15,2);default:0" json:"discount"`
	ReturnAmount      float64    `gorm:"type:numeric(15,2);default:0" json:"return_amount"` // Potongan retur pada faktur ini

	Sale       *Sale       `gorm:"foreignKey:SaleID" json:"sale,omitempty"`
	SalesOrder *SalesOrder `gorm:"foreignKey:SalesOrderID" json:"sales_order,omitempty"`
}

type SalesCommissionPayment struct {
	BaseModel
	CompanyID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID       uuid.UUID  `gorm:"type:uuid;not null;index" json:"branch_id"`
	SalesRepID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"sales_rep_id"`
	PaymentNo      string     `gorm:"size:50;index;not null" json:"payment_no"`
	Date           time.Time  `gorm:"not null" json:"date"`
	PaymentMethod  string     `gorm:"size:50;default:'KAS'" json:"payment_method"`
	BGCheckNo      string     `gorm:"size:100" json:"bg_check_no"`
	BGCheckDueDate *time.Time `json:"bg_check_due_date"`
	IsCleared      bool       `gorm:"default:false" json:"is_cleared"`
	ClearedDate    *time.Time `json:"cleared_date"`
	TotalAmount    float64    `gorm:"type:numeric(15,2);default:0" json:"total_amount"`
	Notes          string     `gorm:"type:text" json:"notes"`
	CreatedBy      uuid.UUID  `gorm:"type:uuid;not null" json:"created_by"`
	UpdatedBy      *uuid.UUID `gorm:"type:uuid" json:"updated_by"`

	SalesRep *SalesRepresentative `gorm:"foreignKey:SalesRepID" json:"sales_rep,omitempty"`
	User     *User                `gorm:"foreignKey:CreatedBy" json:"user,omitempty"`
	Modifier *User                `gorm:"foreignKey:UpdatedBy" json:"modifier,omitempty"`
}

type SalesDelivery struct {
	BaseModel
	CompanyID    uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID     uuid.UUID `gorm:"type:uuid;not null;index" json:"branch_id"`
	DeliveryNo   string    `gorm:"size:50;index;not null" json:"delivery_no"`
	TrackingNo   string    `gorm:"size:100;index" json:"tracking_no"`
	Courier      string    `gorm:"size:100;default:'JNE'" json:"courier"`
	Sender       string    `gorm:"size:100" json:"sender"`
	Recipient    string    `gorm:"size:100;not null" json:"recipient"`
	TotalOrder   float64   `gorm:"type:numeric(15,2);default:0" json:"total_order"`
	ActualWeight float64   `gorm:"type:numeric(15,2);not null;default:0" json:"actual_weight"` // hasil timbang satu surat jalan (gram), 0 = tidak ditimbang
	Status       string    `gorm:"size:50;default:'DIPROSES'" json:"status"`
	DeliveryDate time.Time `gorm:"not null" json:"delivery_date"`
	Notes        string    `gorm:"type:text" json:"notes"`
	CreatedBy    uuid.UUID `gorm:"type:uuid;not null" json:"created_by"`
	// Menu Pengiriman PBF
	DeliveryType string     `gorm:"size:20;not null;default:''" json:"delivery_type"`     // DIAMBIL, SOPIR, EKSPEDISI
	ManifestNo   string     `gorm:"size:50;not null;default:'';index" json:"manifest_no"` // kiriman ekspedisi gabungan (banyak surat jalan, satu resi)
	DriverID     *uuid.UUID `gorm:"type:uuid;index" json:"driver_id"`
	ProofURLs    string     `gorm:"column:proof_urls;type:text;not null;default:''" json:"proof_urls"` // foto bukti, satu alamat per baris
	ProofBy      *uuid.UUID `gorm:"type:uuid" json:"proof_by"`
	ProofAt      *time.Time `json:"proof_at"`
	PickedUpAt   *time.Time `json:"picked_up_at"` // SOPIR: jam sopir scan label box di gudang

	User *User `gorm:"foreignKey:CreatedBy" json:"user,omitempty"`
}

// DeviceToken: token FCM HP picker/checker untuk notifikasi nota masuk.
type DeviceToken struct {
	BaseModel
	UserID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"user_id"`
	CompanyID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	Token      string     `gorm:"type:text;not null;uniqueIndex" json:"token"`
	Platform   string     `gorm:"size:20" json:"platform"`
	LastSeenAt *time.Time `json:"last_seen_at"`
}
