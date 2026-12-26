package services

import (
	"fmt"
	"log"
	"math"

	"farmasi/backend/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// syncRack: menjaga stok per rak setelah mutasi. total = saldo gudang sesudah mutasi (satuan dasar).
// Barang masuk (pembelian / item masuk) menambah rak satuan yang dibeli bila satuan itu punya rak.
// Barang keluar dengan RackUnitID mengurangi rak satuan itu. Apa pun jalurnya, jumlah di rak tidak pernah
// melebihi saldo: kelebihannya diambil dari satuan terkecil dulu; kemasan besar yang terpakai sebagian
// dianggap dibuka, sisanya menjadi "Belum ditempatkan".
func syncRack(tx *gorm.DB, p StockMutationParams, total float64) error {
	if err := syncRackRows(tx, p, total); err != nil {
		return err
	}
	// Sesudah transaksi: sisa rak eceran <= batas → tugas isi ulang (lihat rack_task.go)
	evaluateReplenish(tx, p)
	return nil
}

func syncRackRows(tx *gorm.DB, p StockMutationParams, total float64) error {
	if p.MovementType == "IN" && p.RackUnitID != nil && (p.DocType == "PURCHASE" || p.DocType == "ITEM_IN") {
		if err := receiveToRack(tx, p); err != nil {
			return err
		}
	}
	if p.MovementType == "OUT" && p.RackUnitID != nil {
		checkRackShort(tx, p)
	}
	var rows []models.RackStock
	if err := tx.Where("warehouse_id = ? AND product_id = ?", p.WarehouseID, p.ProductID).Find(&rows).Error; err != nil || len(rows) == 0 {
		return err
	}
	var convs []models.UnitConversion
	if err := tx.Where("product_id = ?", p.ProductID).Find(&convs).Error; err != nil {
		return err
	}
	mult := map[uuid.UUID]float64{}
	for _, c := range convs {
		mult[c.FromUnitID] = c.Multiplier
	}
	before := make([]float64, len(rows))
	for i, r := range rows {
		before[i] = r.Qty
	}
	if p.MovementType == "OUT" && p.RackUnitID != nil {
		for i := range rows {
			if rows[i].UnitID == *p.RackUnitID {
				rows[i].Qty -= math.Min(rows[i].Qty, p.Qty)
			}
		}
	}
	preFit := make([]float64, len(rows))
	for i := range rows {
		preFit[i] = rows[i].Qty
	}
	FitRacks(rows, mult, total)
	for i := range rows {
		if math.Abs(rows[i].Qty-before[i]) > 0.00001 {
			if err := tx.Model(&rows[i]).Update("qty", rows[i].Qty).Error; err != nil {
				return err
			}
		}
		// Rak dikecilkan otomatis karena melebihi saldo gudang (bukan pemakaian biasa): catat supaya ada jejaknya
		if preFit[i]-rows[i].Qty > 0.00001 {
			logRackAdjust(tx, p, rows[i], mult[rows[i].UnitID], preFit[i], rows[i].Qty, total)
		}
	}
	return nil
}

// logRackAdjust mencatat penyesuaian isi rak otomatis (tipe SESUAIKAN). Gagal mencatat tidak boleh menggagalkan mutasi stok.
func logRackAdjust(tx *gorm.DB, p StockMutationParams, row models.RackStock, mult, oldBase, newBase, total float64) {
	if mult < 1 {
		mult = 1
	}
	const sp = "rack_adjust_log"
	if tx.SavePoint(sp).Error != nil {
		return
	}
	entry := models.RackMovementLog{
		CompanyID: p.CompanyID, WarehouseID: p.WarehouseID, ProductID: p.ProductID, Type: "SESUAIKAN",
		FromUnitID: row.UnitID, ToUnitID: row.UnitID, FromQty: oldBase / mult, ToQty: newBase / mult,
		BatchNumber: p.BatchNumber, UserID: p.CreatedBy, UserName: "Sistem",
		Note: fmt.Sprintf("Isi rak disesuaikan otomatis %g → %g karena saldo gudang jadi %g (%s %s %s %g, satuan dasar)",
			oldBase/mult, newBase/mult, total, p.DocType, p.DocNo, p.MovementType, p.Qty),
	}
	if err := tx.Create(&entry).Error; err != nil {
		log.Printf("[Rack] gagal mencatat penyesuaian rak: %v", err)
		tx.RollbackTo(sp)
	}
}

// receiveToRack: p.Qty sudah dalam satuan dasar. Satuan dengan rak ATAU tempat simpan terisi dianggap ditempatkan; selain itu tetap "Belum ditempatkan".
func receiveToRack(tx *gorm.DB, p StockMutationParams) error {
	var labelled bool
	if err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM products WHERE id = @p AND base_unit_id = @u AND (TRIM(COALESCE(rack, '')) <> '' OR TRIM(COALESCE(storage_location, '')) <> ''))
		OR EXISTS (SELECT 1 FROM unit_racks WHERE product_id = @p AND unit_id = @u AND (TRIM(rack) <> '' OR TRIM(COALESCE(storage_location, '')) <> '') AND deleted_at IS NULL)`,
		map[string]interface{}{"p": p.ProductID, "u": *p.RackUnitID}).Scan(&labelled).Error; err != nil {
		return err
	}
	if !labelled {
		return nil // dus masuk tetap "Belum ditempatkan"; isi ulang eceran mengambilnya dari sini (lihat MoveRackStock)
	}
	res := tx.Model(&models.RackStock{}).Where("warehouse_id = ? AND product_id = ? AND unit_id = ?", p.WarehouseID, p.ProductID, *p.RackUnitID).
		Update("qty", gorm.Expr("qty + ?", p.Qty))
	if res.Error != nil || res.RowsAffected > 0 {
		return res.Error
	}
	return tx.Create(&models.RackStock{WarehouseID: p.WarehouseID, ProductID: p.ProductID, UnitID: *p.RackUnitID, Qty: p.Qty}).Error
}

// FitRacks mengurangi isi rak sampai jumlahnya tidak melebihi total. mult: isi tiap satuan (kosong = satuan dasar).
func FitRacks(rows []models.RackStock, mult map[uuid.UUID]float64, total float64) {
	over := -math.Max(total, 0)
	order := make([]int, len(rows))
	for i := range rows {
		over += rows[i].Qty
		order[i] = i
	}
	size := func(i int) float64 { return math.Max(mult[rows[i].UnitID], 1) }
	for i := 1; i < len(order); i++ {
		for j := i; j > 0 && size(order[j]) < size(order[j-1]); j-- {
			order[j], order[j-1] = order[j-1], order[j]
		}
	}
	for _, i := range order {
		if over <= 0.00001 {
			return
		}
		take := over
		if m := size(i); m > 1 {
			take = math.Ceil(over/m-0.00001) * m
		}
		take = math.Min(take, rows[i].Qty)
		rows[i].Qty -= take
		over -= take
	}
}

// checkRackShort: barang keluar (penjualan dibukukan, dll.) diambil dari rak satuan p.RackUnitID. Bila satuan itu punya
// rak tetapi isinya lebih kecil dari jumlah keluar, selisihnya dicatat (tipe KURANG_RAK): barang diambil dari tempat lain
// atau catatan rak tidak sinkron dengan fisik. Pencatatan tidak boleh menggagalkan mutasi stok.
func checkRackShort(tx *gorm.DB, p StockMutationParams) {
	var labelled bool
	if err := tx.Raw(`SELECT EXISTS (SELECT 1 FROM products WHERE id = @p AND base_unit_id = @u AND TRIM(COALESCE(rack, '')) <> '')
		OR EXISTS (SELECT 1 FROM unit_racks WHERE product_id = @p AND unit_id = @u AND TRIM(rack) <> '' AND deleted_at IS NULL)`,
		map[string]interface{}{"p": p.ProductID, "u": *p.RackUnitID}).Scan(&labelled).Error; err != nil || !labelled {
		return
	}
	var have float64
	tx.Model(&models.RackStock{}).Where("warehouse_id = ? AND product_id = ? AND unit_id = ?", p.WarehouseID, p.ProductID, *p.RackUnitID).
		Select("COALESCE(SUM(qty), 0)").Scan(&have)
	if have+0.00001 >= p.Qty {
		return
	}
	mult := 1.0
	var conv models.UnitConversion
	if tx.Where("product_id = ? AND from_unit_id = ?", p.ProductID, *p.RackUnitID).First(&conv).Error == nil && conv.Multiplier >= 1 {
		mult = conv.Multiplier
	}
	const sp = "rack_short_log"
	if tx.SavePoint(sp).Error != nil {
		return
	}
	entry := models.RackMovementLog{
		CompanyID: p.CompanyID, WarehouseID: p.WarehouseID, ProductID: p.ProductID, Type: "KURANG_RAK",
		FromUnitID: *p.RackUnitID, ToUnitID: *p.RackUnitID, FromQty: have / mult, ToQty: p.Qty / mult,
		BatchNumber: p.BatchNumber, ExpiredDate: p.ExpiredDate, UserID: p.CreatedBy, UserName: "Sistem",
		Note: fmt.Sprintf("%s %s keluar %g, isi rak hanya %g: kurang %g diambil dari luar rak atau catatan rak tidak sinkron",
			p.DocType, p.DocNo, p.Qty/mult, have/mult, (p.Qty-have)/mult),
	}
	if err := tx.Create(&entry).Error; err != nil {
		log.Printf("[Rack] gagal mencatat kekurangan rak: %v", err)
		tx.RollbackTo(sp)
	}
}
