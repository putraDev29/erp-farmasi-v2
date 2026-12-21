package models

import "github.com/google/uuid"

// UnitRack: rak & tempat simpan untuk satuan selain satuan dasar (satuan dasar memakai Product.Rack / StorageLocation).
// Dipisah dari UnitConversion karena konversi dibuat ulang setiap item disimpan.
type UnitRack struct {
	BaseModel
	CompanyID       uuid.UUID `gorm:"type:uuid;not null;index" json:"company_id"`
	ProductID       uuid.UUID `gorm:"type:uuid;not null;index" json:"product_id"`
	UnitID          uuid.UUID `gorm:"type:uuid;not null" json:"unit_id"`
	Rack            string    `gorm:"size:100" json:"rack"`
	StorageLocation string    `gorm:"size:200" json:"storage_location"`
}

// RackStock: bagian stok gudang yang sudah ditempatkan di rak satu satuan. Qty dalam satuan dasar.
// Stok total tetap di StockBalance; sisanya tampil sebagai "Belum ditempatkan".
type RackStock struct {
	BaseModel
	WarehouseID uuid.UUID `gorm:"type:uuid;not null;index:idx_rack_stock" json:"warehouse_id"`
	ProductID   uuid.UUID `gorm:"type:uuid;not null;index:idx_rack_stock" json:"product_id"`
	UnitID      uuid.UUID `gorm:"type:uuid;not null" json:"unit_id"`
	Qty         float64   `gorm:"type:numeric(15,4);not null;default:0" json:"qty"`
}
