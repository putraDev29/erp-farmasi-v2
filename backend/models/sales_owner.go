package models

import (
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Sales di pesanan & faktur mengikuti sales penanggung jawab pelanggan, dari mana pun pesanan dibuat
// (Admin, aplikasi Sales, aplikasi Pelanggan). Dipasang di sini agar semua jalur pembuatan memakai aturan yang sama.

func customerOwner(tx *gorm.DB, customerID uuid.UUID) *uuid.UUID {
	if customerID == uuid.Nil {
		return nil
	}
	var c struct{ SalesRepID *uuid.UUID }
	tx.Session(&gorm.Session{NewDB: true}).Raw("SELECT sales_rep_id FROM customers WHERE id = ?", customerID).Scan(&c)
	return c.SalesRepID
}

func (o *SalesOrder) BeforeCreate(tx *gorm.DB) error {
	if owner := customerOwner(tx, o.CustomerID); owner != nil {
		o.SalesRepID = owner
	}
	return o.BaseModel.BeforeCreate(tx)
}

func (s *Sale) BeforeCreate(tx *gorm.DB) error {
	if s.SalesOrderID != nil && s.SalesRepID == nil {
		var o struct{ SalesRepID *uuid.UUID }
		tx.Session(&gorm.Session{NewDB: true}).Raw("SELECT sales_rep_id FROM sales_orders WHERE id = ?", *s.SalesOrderID).Scan(&o)
		s.SalesRepID = o.SalesRepID
	}
	if s.SalesOrderID == nil || s.SalesRepID == nil {
		if owner := customerOwner(tx, s.CustomerID); owner != nil {
			s.SalesRepID = owner
		}
	}
	return s.BaseModel.BeforeCreate(tx)
}

// SalesForDoc: sales dokumen saat diedit. Pelanggan diganti / sales kosong → ikut sales penanggung jawab pelanggan.
func SalesForDoc(tx *gorm.DB, customerID uuid.UUID, picked *uuid.UUID, customerChanged bool) *uuid.UUID {
	if picked != nil && *picked == uuid.Nil {
		picked = nil
	}
	if picked == nil || customerChanged {
		if owner := customerOwner(tx, customerID); owner != nil {
			return owner
		}
	}
	return picked
}
