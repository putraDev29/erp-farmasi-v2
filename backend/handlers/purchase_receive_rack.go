package handlers

import (
	"fmt"
	"log"
	"math"
	"strings"

	"farmasi/backend/models"
	"farmasi/backend/services"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// setUnitLabel menyimpan rak / lokasi penyimpanan satu satuan obat. Hanya isian yang tidak kosong yang menimpa;
// satuan dasar menyimpannya di data obat, satuan lain di unit_racks.
func setUnitLabel(tx *gorm.DB, companyID uuid.UUID, p models.Product, unitID uuid.UUID, rack, storage string) error {
	rack, storage = strings.TrimSpace(rack), strings.TrimSpace(storage)
	if rack != "" {
		rack = normRackCode(rack)
	}
	if rack == "" && storage == "" {
		return nil
	}
	if p.BaseUnitID != nil && *p.BaseUnitID == unitID {
		upd := map[string]interface{}{}
		if rack != "" {
			upd["rack"] = rack
		}
		if storage != "" {
			upd["storage_location"] = storage
		}
		return tx.Model(&models.Product{}).Where("id = ?", p.ID).Updates(upd).Error
	}
	var cur models.UnitRack
	res := tx.Where("product_id = ? AND unit_id = ?", p.ID, unitID).Limit(1).Find(&cur)
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return tx.Create(&models.UnitRack{CompanyID: companyID, ProductID: p.ID, UnitID: unitID, Rack: rack, StorageLocation: storage}).Error
	}
	upd := map[string]interface{}{}
	if rack != "" {
		upd["rack"] = rack
	}
	if storage != "" {
		upd["storage_location"] = storage
	}
	return tx.Model(&models.UnitRack{}).Where("id = ?", cur.ID).Updates(upd).Error
}

// applyReceiveRack memasang rak & lokasi penyimpanan pilihan petugas gudang untuk satuan yang dibeli, SEBELUM stok masuk,
// supaya barang yang diterima langsung tercatat di rak itu. Kegagalan tidak menggagalkan persetujuan
// (barang tetap masuk sebagai "Belum ditempatkan").
func applyReceiveRack(tx *gorm.DB, companyID uuid.UUID, it models.PurchaseItem) {
	if strings.TrimSpace(it.ReceiveRack) == "" && strings.TrimSpace(it.ReceiveStorage) == "" {
		return
	}
	sp := "rcv_rack_" + strings.ReplaceAll(it.ID.String(), "-", "")
	tx.SavePoint(sp)
	var p models.Product
	if err := tx.First(&p, "id = ?", it.ProductID).Error; err != nil {
		log.Printf("[Rack] penerimaan: obat tidak terbaca: %v", err)
		tx.RollbackTo(sp)
		return
	}
	if err := setUnitLabel(tx, companyID, p, it.UnitID, it.ReceiveRack, it.ReceiveStorage); err != nil {
		log.Printf("[Rack] gagal memasang rak penerimaan: %v", err)
		tx.RollbackTo(sp)
	}
}

// applyReceiveOpen membuka sebagian kemasan yang baru diterima langsung ke rak satuan eceran (satu tingkat di bawahnya),
// SESUDAH stok masuk. Sama seperti tombol "Buka 1" di master item, tetapi sejumlah yang dipilih gudang saat menerima.
func applyReceiveOpen(tx *gorm.DB, companyID, warehouseID, userID uuid.UUID, it models.PurchaseItem, docNo string) {
	if it.ReceiveOpenQty <= 0 {
		return
	}
	sp := "rcv_open_" + strings.ReplaceAll(it.ID.String(), "-", "")
	tx.SavePoint(sp)
	fail := func(err error) {
		log.Printf("[Rack] buka kemasan saat penerimaan %s gagal: %v", docNo, err)
		tx.RollbackTo(sp)
	}
	var p models.Product
	if err := tx.First(&p, "id = ?", it.ProductID).Error; err != nil {
		fail(err)
		return
	}
	units, err := rackUnits(tx, []models.Product{p}, []uuid.UUID{warehouseID})
	if err != nil {
		fail(err)
		return
	}
	list := units[p.ID]
	var from, to *rackUnit
	for i := range list {
		if list[i].UnitID == it.UnitID && i > 0 {
			from, to = &list[i], &list[i-1]
		}
	}
	if from == nil {
		fail(fmt.Errorf("satuan %s tidak punya satuan yang lebih kecil", it.UnitID))
		return
	}
	if err := setUnitLabel(tx, companyID, p, to.UnitID, it.ReceiveOpenRack, ""); err != nil {
		fail(err)
		return
	}
	got, err := services.MoveRackStock(tx, warehouseID, p.ID, from.UnitID, to.UnitID, it.ReceiveOpenQty)
	if err != nil {
		fail(err)
		return
	}
	entry := models.RackMovementLog{
		CompanyID: companyID, WarehouseID: warehouseID, ProductID: p.ID, Type: "BUKA_DUS",
		FromUnitID: from.UnitID, ToUnitID: to.UnitID, FromQty: it.ReceiveOpenQty, ToQty: got,
		RackName: strings.TrimSpace(it.ReceiveOpenRack), UserID: userID, UserName: ffUserName(userID),
		Note: fmt.Sprintf("Dibuka saat penerimaan %s (pilihan petugas gudang)", docNo),
	}
	if err := tx.Create(&entry).Error; err != nil {
		log.Printf("[Rack] gagal mencatat buka kemasan penerimaan: %v", err)
	}
}

// fillReceiveRackHints mengisi rak & penyimpanan sebelumnya per satuan untuk tiap baris faktur (hanya untuk tampilan HP).
func fillReceiveRackHints(db *gorm.DB, purchase *models.Purchase) {
	if len(purchase.Items) == 0 {
		return
	}
	ids := make([]uuid.UUID, 0, len(purchase.Items))
	for _, it := range purchase.Items {
		ids = append(ids, it.ProductID)
	}
	var products []models.Product
	if err := db.Where("id IN ?", ids).Find(&products).Error; err != nil || len(products) == 0 {
		return
	}
	units, err := rackUnits(db, products, []uuid.UUID{purchase.WarehouseID})
	if err != nil {
		return
	}
	for i := range purchase.Items {
		list := units[purchase.Items[i].ProductID]
		if len(list) == 0 {
			continue
		}
		h := &models.ReceiveRackHint{}
		for _, u := range list {
			h.Units = append(h.Units, models.ReceiveRackUnit{
				UnitID: u.UnitID, UnitName: u.UnitName, Multiplier: u.Multiplier, Rack: u.Rack, StorageLocation: u.StorageLocation,
			})
		}
		purchase.Items[i].RackHint = h
	}
}

// receiveOpenLimit: jumlah kemasan yang boleh dibuka tidak melebihi qty baris dan harus bilangan bulat.
func receiveOpenLimit(qty, open float64) bool {
	return open >= 0 && open <= qty+1e-6 && math.Abs(open-math.Round(open)) < 1e-6
}
