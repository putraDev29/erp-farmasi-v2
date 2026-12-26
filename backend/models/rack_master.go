package models

import "github.com/google/uuid"

// RackLocation: master rak. Kode (huruf besar) dipakai sebagai nama rak di UnitRack dan Product.Rack
// (tetap teks, dicocokkan tanpa memandang huruf besar/kecil), jadi data rak lama tetap berlaku.
type RackLocation struct {
	BaseModel
	CompanyID uuid.UUID `gorm:"type:uuid;not null;uniqueIndex:ux_rack_location_code,priority:1,where:deleted_at IS NULL" json:"company_id"`
	Code      string    `gorm:"size:100;not null;uniqueIndex:ux_rack_location_code,priority:2,where:deleted_at IS NULL" json:"code"`
	Name      string    `gorm:"size:150" json:"name"`
	Kind      string    `gorm:"size:10;not null;default:'ABJAD'" json:"kind"` // ABJAD (huruf pertama nama obat) atau KHUSUS
	IsActive  bool      `gorm:"not null;default:true" json:"is_active"`
	Notes     string    `gorm:"size:300" json:"notes"`
}
