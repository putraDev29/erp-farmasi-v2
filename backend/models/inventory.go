package models

import (
	"time"

	"github.com/google/uuid"
)

type StockBalance struct {
	BaseModel
	WarehouseID  uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:idx_wh_product" json:"warehouse_id"`
	ProductID    uuid.UUID  `gorm:"type:uuid;not null;uniqueIndex:idx_wh_product" json:"product_id"`
	Qty          float64    `gorm:"type:numeric(15,4);default:0;not null" json:"qty"`
	ReservedQty  float64    `gorm:"type:numeric(15,4);default:0;not null" json:"reserved_qty"`
	AvailableQty float64    `gorm:"type:numeric(15,4);default:0;not null" json:"available_qty"`
	AvgCost      float64    `gorm:"type:numeric(15,4);default:0;not null" json:"avg_cost"`
	BatchNumber  string     `gorm:"size:100" json:"batch_number"`
	ExpiredDate  *time.Time `json:"expired_date"`

	Warehouse *Warehouse `gorm:"foreignKey:WarehouseID" json:"warehouse,omitempty"`
	Product   *Product   `gorm:"foreignKey:ProductID" json:"product,omitempty"`
}

type StockMovement struct {
	BaseModel
	CompanyID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"branch_id"`
	WarehouseID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"warehouse_id"`
	ProductID    uuid.UUID  `gorm:"type:uuid;not null;index" json:"product_id"`
	DocType      string     `gorm:"size:50;not null;index" json:"doc_type"` // PURCHASE, SALE, TRANSFER_IN, TRANSFER_OUT, OPNAME, ADJUSTMENT, ASSEMBLY_IN, ASSEMBLY_OUT, OPENING, ITEM_IN, ITEM_OUT
	DocNo        string     `gorm:"size:50;not null;index" json:"doc_no"`
	MovementType string     `gorm:"size:10;not null" json:"movement_type"` // IN or OUT
	Qty          float64    `gorm:"type:numeric(15,4);not null" json:"qty"`
	CostPerUnit  float64    `gorm:"type:numeric(15,4);default:0" json:"cost_per_unit"`
	TotalCost    float64    `gorm:"type:numeric(15,4);default:0" json:"total_cost"`
	BalanceAfter float64    `gorm:"type:numeric(15,4);not null" json:"balance_after"`
	BatchNumber  string     `gorm:"size:100" json:"batch_number"`
	ExpiredDate  *time.Time `json:"expired_date"`
	Notes        string     `gorm:"type:text" json:"notes"`
	CreatedBy    uuid.UUID  `gorm:"type:uuid;not null" json:"created_by"`

	Warehouse *Warehouse `gorm:"foreignKey:WarehouseID" json:"warehouse,omitempty"`
	Product   *Product   `gorm:"foreignKey:ProductID" json:"product,omitempty"`
	User      *User      `gorm:"foreignKey:CreatedBy" json:"user,omitempty"`
}

// DocCancel: dokumen yang dibatalkan tetap tersimpan (tidak dihapus), stok & jurnalnya dibalik.
type DocCancel struct {
	CancelledAt     *time.Time `json:"cancelled_at,omitempty"`
	CancelledByName string     `gorm:"size:100" json:"cancelled_by_name"`
	CancelReason    string     `gorm:"size:255" json:"cancel_reason"`
}

type StockOpname struct {
	BaseModel
	CompanyID   uuid.UUID         `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID    uuid.UUID         `gorm:"type:uuid;not null;index" json:"branch_id"`
	WarehouseID uuid.UUID         `gorm:"type:uuid;not null;index" json:"warehouse_id"`
	OpnameNo    string            `gorm:"size:50;index;not null" json:"opname_no"`
	Date        time.Time         `gorm:"not null" json:"date"`
	Status      string            `gorm:"size:20;default:'DRAFT';not null" json:"status"` // DRAFT, MENUNGGU_PERSETUJUAN, COMPLETED, CANCELLED
	Notes       string            `gorm:"type:text" json:"notes"`
	Scope       string            `gorm:"size:200" json:"scope"` // keterangan cakupan: semua stok / kategori / rak / obat tertentu
	CreatedBy   uuid.UUID         `gorm:"type:uuid;not null" json:"created_by"`
	Items       []StockOpnameItem `gorm:"foreignKey:OpnameID" json:"items,omitempty"`

	CreatedByName   string     `gorm:"size:100" json:"created_by_name"`
	SubmittedAt     *time.Time `json:"submitted_at,omitempty"`
	SubmittedBy     *uuid.UUID `gorm:"type:uuid" json:"submitted_by,omitempty"`
	SubmittedByName string     `gorm:"size:100" json:"submitted_by_name"`
	ApprovedAt      *time.Time `json:"approved_at,omitempty"`
	ApprovedByName  string     `gorm:"size:100" json:"approved_by_name"`
	RejectNote      string     `gorm:"size:255" json:"reject_note"`
	Kind            string     `gorm:"size:12;not null;default:'BIASA'" json:"kind"` // BIASA, SALDO_AWAL (selisih lebih = saldo awal persediaan, lawan Modal; bukan pendapatan)
	FreezeStock     bool       `gorm:"default:false" json:"freeze_stock"`            // obat di lembar ini tidak boleh bergerak sampai lembar selesai
	GainValue       float64    `gorm:"type:numeric(15,2);default:0" json:"gain_value"`
	LossValue       float64    `gorm:"type:numeric(15,2);default:0" json:"loss_value"`
	DiffAccountID   *uuid.UUID `gorm:"type:uuid" json:"diff_account_id"` // akun selisih opname (lebih = kredit, kurang = debit); kosong = akun dari Pengaturan Akun "Selisih Opname"
	DocCancel

	Warehouse *Warehouse `gorm:"foreignKey:WarehouseID" json:"warehouse,omitempty"`
	User      *User      `gorm:"foreignKey:CreatedBy" json:"user,omitempty"`
}

type StockOpnameItem struct {
	BaseModel
	OpnameID      uuid.UUID `gorm:"type:uuid;not null;index" json:"opname_id"`
	ProductID     uuid.UUID `gorm:"type:uuid;not null;index" json:"product_id"`
	SystemQty     float64   `gorm:"type:numeric(15,4);not null" json:"system_qty"`
	PhysicalQty   float64   `gorm:"type:numeric(15,4);not null" json:"physical_qty"`
	DifferenceQty float64   `gorm:"type:numeric(15,4);not null" json:"difference_qty"`
	CostPerUnit   float64   `gorm:"type:numeric(15,4);default:0" json:"cost_per_unit"`
	TotalVariance float64   `gorm:"type:numeric(15,4);default:0" json:"total_variance"`
	Notes         string    `gorm:"size:255" json:"notes"`

	BatchNumber   string     `gorm:"size:100" json:"batch_number"` // kosong = stok lama tanpa batch
	ExpiredDate   *time.Time `json:"expired_date,omitempty"`
	Uncounted     bool       `gorm:"default:false" json:"uncounted"`     // belum dihitung: tidak ikut disesuaikan
	NeedsRecount  bool       `gorm:"default:false" json:"needs_recount"` // stok bergerak antara cetak lembar & impor Excel
	CountedAt     *time.Time `json:"counted_at,omitempty"`
	CountedByName string     `gorm:"size:100" json:"counted_by_name"`
	Recounted     bool       `gorm:"default:false" json:"recounted"` // sudah dihitung ulang setelah hitungan lama diarsipkan

	Product *Product `gorm:"foreignKey:ProductID" json:"product,omitempty"`
}

// StockQuarantineLog: riwayat karantina per batch. Jumlah yang sedang dikarantina ada di ProductBatch.QuarantineQty.
type StockQuarantineLog struct {
	BaseModel
	CompanyID     uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID      uuid.UUID `gorm:"type:uuid;not null;index" json:"branch_id"`
	WarehouseID   uuid.UUID `gorm:"type:uuid;not null;index" json:"warehouse_id"`
	ProductID     uuid.UUID `gorm:"type:uuid;not null;index" json:"product_id"`
	BatchID       uuid.UUID `gorm:"type:uuid;not null;index" json:"batch_id"`
	BatchNumber   string    `gorm:"size:100" json:"batch_number"`
	ExpiredDate   time.Time `json:"expired_date"`
	Kind          string    `gorm:"size:10;not null" json:"kind"` // HOLD, RELEASE, OUT
	Qty           float64   `gorm:"type:numeric(15,4);not null" json:"qty"`
	BalanceAfter  float64   `gorm:"type:numeric(15,4);default:0" json:"balance_after"`
	Reason        string    `gorm:"size:50" json:"reason"`
	Notes         string    `gorm:"type:text" json:"notes"`
	DocNo         string    `gorm:"size:50" json:"doc_no"`
	CreatedBy     uuid.UUID `gorm:"type:uuid;not null" json:"created_by"`
	CreatedByName string    `gorm:"size:100" json:"created_by_name"`

	Warehouse *Warehouse `gorm:"foreignKey:WarehouseID" json:"warehouse,omitempty"`
	Product   *Product   `gorm:"foreignKey:ProductID" json:"product,omitempty"`
}

// CostCorrection: koreksi HPP rata-rata satu obat di satu gudang, selisih nilainya dijurnal.
type CostCorrection struct {
	BaseModel
	CompanyID     uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID      uuid.UUID `gorm:"type:uuid;not null;index" json:"branch_id"`
	WarehouseID   uuid.UUID `gorm:"type:uuid;not null;index" json:"warehouse_id"`
	ProductID     uuid.UUID `gorm:"type:uuid;not null;index" json:"product_id"`
	DocNo         string    `gorm:"size:50;not null;index" json:"doc_no"`
	Qty           float64   `gorm:"type:numeric(15,4);not null" json:"qty"`
	OldCost       float64   `gorm:"type:numeric(15,4);not null" json:"old_cost"`
	NewCost       float64   `gorm:"type:numeric(15,4);not null" json:"new_cost"`
	DiffValue     float64   `gorm:"type:numeric(15,2);not null" json:"diff_value"`
	Reason        string    `gorm:"size:255;not null" json:"reason"`
	CreatedBy     uuid.UUID `gorm:"type:uuid;not null" json:"created_by"`
	CreatedByName string    `gorm:"size:100" json:"created_by_name"`

	Warehouse *Warehouse `gorm:"foreignKey:WarehouseID" json:"warehouse,omitempty"`
	Product   *Product   `gorm:"foreignKey:ProductID" json:"product,omitempty"`
}

// 1. Item Masuk (Inbound Item Entry)
type ItemEntry struct {
	BaseModel
	CompanyID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"branch_id"`
	WarehouseID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"warehouse_id"`
	DocNo         string     `gorm:"size:50;index;not null" json:"doc_no"`
	Date          time.Time  `gorm:"not null" json:"date"`
	AccountCode   string     `gorm:"size:50;default:'5-2201 - ITEM MASUK'" json:"account_code"`
	TotalItems    float64    `gorm:"type:numeric(15,4);default:0" json:"total_items"`
	SubTotal      float64    `gorm:"type:numeric(15,2);default:0" json:"sub_total"`
	Notes         string     `gorm:"type:text" json:"notes"`
	ComputerName  string     `gorm:"size:100;default:'SERVER'" json:"computer_name"`
	CreatedBy     uuid.UUID  `gorm:"type:uuid;not null" json:"created_by"`
	UpdatedBy     *uuid.UUID `gorm:"type:uuid" json:"updated_by,omitempty"`
	CreatedByName string     `gorm:"size:100" json:"created_by_name"`
	UpdatedByName string     `gorm:"size:100" json:"updated_by_name"`
	// Status: MENUNGGU_VERIFIKASI (stok & jurnal belum dibukukan) → POSTED setelah Admin
	// memverifikasi dan mengisi No. Batch & ED. Data lama otomatis POSTED.
	Status         string          `gorm:"size:30;default:'POSTED';index" json:"status"`
	VerifiedAt     *time.Time      `json:"verified_at,omitempty"`
	VerifiedBy     *uuid.UUID      `gorm:"type:uuid" json:"verified_by,omitempty"`
	VerifiedByName string          `gorm:"size:100" json:"verified_by_name"`
	Items          []ItemEntryItem `gorm:"foreignKey:ItemEntryID" json:"items,omitempty"`

	Warehouse *Warehouse `gorm:"foreignKey:WarehouseID" json:"warehouse,omitempty"`
}

type ItemEntryItem struct {
	BaseModel
	ItemEntryID uuid.UUID  `gorm:"type:uuid;not null;index" json:"item_entry_id"`
	ProductID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"product_id"`
	ProductCode string     `gorm:"size:50" json:"product_code"`
	ProductName string     `gorm:"size:150" json:"product_name"`
	Brand       string     `gorm:"size:100" json:"brand"`
	Qty         float64    `gorm:"type:numeric(15,4);not null" json:"qty"`
	UnitID      *uuid.UUID `gorm:"type:uuid" json:"unit_id,omitempty"`
	UnitName    string     `gorm:"size:50" json:"unit_name"`
	UnitPrice   float64    `gorm:"type:numeric(15,2);default:0" json:"unit_price"`
	TotalPrice  float64    `gorm:"type:numeric(15,2);default:0" json:"total_price"`
	BatchNumber string     `gorm:"size:100" json:"batch_number"`
	ExpiredDate *time.Time `json:"expired_date,omitempty"`

	Product *Product `gorm:"foreignKey:ProductID" json:"product,omitempty"`
}

// 2. Item Keluar (Outbound Item Exit)
type ItemExit struct {
	BaseModel
	CompanyID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"branch_id"`
	WarehouseID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"warehouse_id"`
	DocNo         string     `gorm:"size:50;index;not null" json:"doc_no"`
	Date          time.Time  `gorm:"not null" json:"date"`
	AccountCode   string     `gorm:"size:50;default:'5-2202 - ITEM KELUAR'" json:"account_code"`
	TotalItems    float64    `gorm:"type:numeric(15,4);default:0" json:"total_items"`
	Notes         string     `gorm:"type:text" json:"notes"`
	ComputerName  string     `gorm:"size:100;default:'SERVER'" json:"computer_name"`
	CreatedBy     uuid.UUID  `gorm:"type:uuid;not null" json:"created_by"`
	UpdatedBy     *uuid.UUID `gorm:"type:uuid" json:"updated_by,omitempty"`
	CreatedByName string     `gorm:"size:100" json:"created_by_name"`
	UpdatedByName string     `gorm:"size:100" json:"updated_by_name"`
	Status        string     `gorm:"size:20;default:'POSTED';index" json:"status"` // POSTED, CANCELLED
	Reason        string     `gorm:"size:50" json:"reason"`
	TotalValue    float64    `gorm:"type:numeric(15,2);default:0" json:"total_value"`
	DocCancel
	Items []ItemExitItem `gorm:"foreignKey:ItemExitID" json:"items,omitempty"`

	Warehouse *Warehouse `gorm:"foreignKey:WarehouseID" json:"warehouse,omitempty"`
}

type ItemExitItem struct {
	BaseModel
	ItemExitID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"item_exit_id"`
	ProductID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"product_id"`
	ProductCode string     `gorm:"size:50" json:"product_code"`
	ProductName string     `gorm:"size:150" json:"product_name"`
	Brand       string     `gorm:"size:100" json:"brand"`
	Qty         float64    `gorm:"type:numeric(15,4);not null" json:"qty"`
	UnitID      *uuid.UUID `gorm:"type:uuid" json:"unit_id,omitempty"`
	UnitName    string     `gorm:"size:50" json:"unit_name"`
	BatchNumber string     `gorm:"size:100" json:"batch_number"`
	ExpiredDate *time.Time `json:"expired_date,omitempty"`
	UnitCost    float64    `gorm:"type:numeric(15,4);default:0" json:"unit_cost"`

	Product *Product `gorm:"foreignKey:ProductID" json:"product,omitempty"`
}

// 3. Pesanan Item Transfer (Transfer Order)
type ItemTransferOrder struct {
	BaseModel
	CompanyID       uuid.UUID               `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID        uuid.UUID               `gorm:"type:uuid;not null;index" json:"branch_id"`
	OrderNo         string                  `gorm:"size:50;index;not null" json:"order_no"`
	Date            time.Time               `gorm:"not null" json:"date"`
	DeliveryDate    time.Time               `gorm:"not null" json:"delivery_date"`
	FromWarehouseID uuid.UUID               `gorm:"type:uuid;not null;index" json:"from_warehouse_id"`
	ToWarehouseID   uuid.UUID               `gorm:"type:uuid;not null;index" json:"to_warehouse_id"`
	TotalQty        float64                 `gorm:"type:numeric(15,4);default:0" json:"total_qty"`
	ReceivedQty     float64                 `gorm:"type:numeric(15,4);default:0" json:"received_qty"`
	Status          string                  `gorm:"size:20;default:'PENDING';not null" json:"status"`       // PENDING, IN_PROGRESS, COMPLETED, CANCELLED
	ProcessStatus   string                  `gorm:"size:20;default:'BELUM';not null" json:"process_status"` // BELUM, SEBAGIAN, SELESAI
	Notes           string                  `gorm:"type:text" json:"notes"`
	CreatedBy       uuid.UUID               `gorm:"type:uuid;not null" json:"created_by"`
	UpdatedBy       *uuid.UUID              `gorm:"type:uuid" json:"updated_by,omitempty"`
	CreatedByName   string                  `gorm:"size:100" json:"created_by_name"`
	UpdatedByName   string                  `gorm:"size:100" json:"updated_by_name"`
	Items           []ItemTransferOrderItem `gorm:"foreignKey:TransferOrderID" json:"items,omitempty"`

	FromWarehouse *Warehouse `gorm:"foreignKey:FromWarehouseID" json:"from_warehouse,omitempty"`
	ToWarehouse   *Warehouse `gorm:"foreignKey:ToWarehouseID" json:"to_warehouse,omitempty"`
}

type ItemTransferOrderItem struct {
	BaseModel
	TransferOrderID uuid.UUID  `gorm:"type:uuid;not null;index" json:"transfer_order_id"`
	ProductID       uuid.UUID  `gorm:"type:uuid;not null;index" json:"product_id"`
	ProductCode     string     `gorm:"size:50" json:"product_code"`
	ProductName     string     `gorm:"size:150" json:"product_name"`
	Brand           string     `gorm:"size:100" json:"brand"`
	Qty             float64    `gorm:"type:numeric(15,4);not null" json:"qty"`
	ReceivedQty     float64    `gorm:"type:numeric(15,4);default:0" json:"received_qty"`
	UnitID          *uuid.UUID `gorm:"type:uuid" json:"unit_id,omitempty"`
	UnitName        string     `gorm:"size:50" json:"unit_name"`

	Product *Product `gorm:"foreignKey:ProductID" json:"product,omitempty"`
}

// 4. Item Transfer (Physical Warehouse Transfer)
type WarehouseTransfer struct {
	BaseModel
	CompanyID       uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID        uuid.UUID  `gorm:"type:uuid;not null;index" json:"branch_id"`
	TransferOrderID *uuid.UUID `gorm:"type:uuid;index" json:"transfer_order_id,omitempty"`
	TransferNo      string     `gorm:"size:50;index;not null" json:"transfer_no"`
	Date            time.Time  `gorm:"not null" json:"date"`
	FromWarehouseID uuid.UUID  `gorm:"type:uuid;not null;index" json:"from_warehouse_id"`
	ToWarehouseID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"to_warehouse_id"`
	TotalItems      float64    `gorm:"type:numeric(15,4);default:0" json:"total_items"`
	Status          string     `gorm:"size:20;default:'RECEIVED';not null" json:"status"` // DRAFT, SENT, RECEIVED, CANCELLED
	Notes           string     `gorm:"type:text" json:"notes"`
	ComputerName    string     `gorm:"size:100;default:'SERVER'" json:"computer_name"`
	CreatedBy       uuid.UUID  `gorm:"type:uuid;not null" json:"created_by"`
	UpdatedBy       *uuid.UUID `gorm:"type:uuid" json:"updated_by,omitempty"`
	CreatedByName   string     `gorm:"size:100" json:"created_by_name"`
	UpdatedByName   string     `gorm:"size:100" json:"updated_by_name"`
	ReceivedAt      *time.Time `json:"received_at,omitempty"`
	ReceivedByName  string     `gorm:"size:100" json:"received_by_name"`
	ReceiveNotes    string     `gorm:"size:255" json:"receive_notes"`
	ShortageAction  string     `gorm:"size:20" json:"shortage_action"` // RETURN = kembali ke gudang asal, LOSS = hilang/rusak di jalan
	LossValue       float64    `gorm:"type:numeric(15,2);default:0" json:"loss_value"`
	DocCancel
	Items []WarehouseTransferItem `gorm:"foreignKey:TransferID" json:"items,omitempty"`

	TransferOrder *ItemTransferOrder `gorm:"foreignKey:TransferOrderID" json:"transfer_order,omitempty"`
	FromWarehouse *Warehouse         `gorm:"foreignKey:FromWarehouseID" json:"from_warehouse,omitempty"`
	ToWarehouse   *Warehouse         `gorm:"foreignKey:ToWarehouseID" json:"to_warehouse,omitempty"`
	User          *User              `gorm:"foreignKey:CreatedBy" json:"user,omitempty"`
}

type WarehouseTransferItem struct {
	BaseModel
	TransferID  uuid.UUID  `gorm:"type:uuid;not null;index" json:"transfer_id"`
	ProductID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"product_id"`
	ProductCode string     `gorm:"size:50" json:"product_code"`
	ProductName string     `gorm:"size:150" json:"product_name"`
	Brand       string     `gorm:"size:100" json:"brand"`
	Qty         float64    `gorm:"type:numeric(15,4);not null" json:"qty"`
	UnitID      *uuid.UUID `gorm:"type:uuid" json:"unit_id,omitempty"`
	UnitName    string     `gorm:"size:50" json:"unit_name"`
	Cost        float64    `gorm:"type:numeric(15,4);default:0" json:"cost"`
	ReceivedQty float64    `gorm:"type:numeric(15,4);default:0" json:"received_qty"`
	BatchNumber string     `gorm:"size:100" json:"batch_number"`
	ExpiredDate *time.Time `json:"expired_date,omitempty"`

	Product *Product `gorm:"foreignKey:ProductID" json:"product,omitempty"`
}

// 5. Saldo Awal (Beginning Stock Balance)
type InitialStockEntry struct {
	BaseModel
	CompanyID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID      uuid.UUID  `gorm:"type:uuid;not null;index" json:"branch_id"`
	WarehouseID   uuid.UUID  `gorm:"type:uuid;not null;index" json:"warehouse_id"`
	ProductID     uuid.UUID  `gorm:"type:uuid;not null;index" json:"product_id"`
	ProductCode   string     `gorm:"size:50;not null" json:"product_code"`
	ProductName   string     `gorm:"size:150;not null" json:"product_name"`
	WarehouseName string     `gorm:"size:100" json:"warehouse_name"`
	Date          time.Time  `gorm:"not null" json:"date"`
	Qty           float64    `gorm:"type:numeric(15,4);default:0;not null" json:"qty"`
	UnitID        *uuid.UUID `gorm:"type:uuid" json:"unit_id,omitempty"`
	UnitName      string     `gorm:"size:50" json:"unit_name"`
	UnitPrice     float64    `gorm:"type:numeric(15,4);default:0;not null" json:"unit_price"`
	TotalPrice    float64    `gorm:"type:numeric(15,2);default:0;not null" json:"total_price"`
	Notes         string     `gorm:"type:text" json:"notes"`
	DocNo         string     `gorm:"size:50;index" json:"doc_no"`
	BatchNumber   string     `gorm:"size:100" json:"batch_number"`
	ExpiredDate   *time.Time `json:"expired_date,omitempty"`
	Status        string     `gorm:"size:20;default:'POSTED';index" json:"status"` // POSTED, CANCELLED
	DocCancel
	CreatedBy     uuid.UUID `gorm:"type:uuid;not null" json:"created_by"`
	CreatedByName string    `gorm:"size:100" json:"created_by_name"`

	Warehouse *Warehouse `gorm:"foreignKey:WarehouseID" json:"warehouse,omitempty"`
	Product   *Product   `gorm:"foreignKey:ProductID" json:"product,omitempty"`
}

// 6. Farmasi Product Batch (FEFO - First Expired, First Out Tracking)
type ProductBatch struct {
	BaseModel
	CompanyID   uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	BranchID    uuid.UUID `gorm:"type:uuid;not null;index" json:"branch_id"`
	WarehouseID uuid.UUID `gorm:"type:uuid;not null;index" json:"warehouse_id"`
	ProductID   uuid.UUID `gorm:"type:uuid;not null;index" json:"product_id"`
	BatchNumber string    `gorm:"size:100;not null;index" json:"batch_number"`
	ExpiredDate time.Time `gorm:"not null;index" json:"expired_date"`
	// Barcode expired (YYMMDDBATCH; data lama KODE/BATCH/YYMMDD), dibuat saat Admin memverifikasi faktur pembelian & mengisi ED
	ExpiryBarcode string     `gorm:"size:150;index" json:"expiry_barcode"`
	InitialQty    float64    `gorm:"type:numeric(15,4);default:0" json:"initial_qty"`
	CurrentQty    float64    `gorm:"type:numeric(15,4);default:0" json:"current_qty"`
	QuarantineQty float64    `gorm:"type:numeric(15,4);default:0;not null" json:"quarantine_qty"` // bagian CurrentQty yang ditahan (rusak, recall, dll)
	CostPrice     float64    `gorm:"type:numeric(15,4);default:0" json:"cost_price"`
	SupplierID    *uuid.UUID `gorm:"type:uuid;index" json:"supplier_id"`
	DocNo         string     `gorm:"size:50" json:"doc_no"`

	Product   *Product   `gorm:"foreignKey:ProductID" json:"product,omitempty"`
	Warehouse *Warehouse `gorm:"foreignKey:WarehouseID" json:"warehouse,omitempty"`
	Supplier  *Supplier  `gorm:"foreignKey:SupplierID" json:"supplier,omitempty"`
}
