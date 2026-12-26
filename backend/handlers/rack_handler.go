package handlers

// Rak & stok per satuan: satu rak per satuan. Stok total tetap per gudang (satuan dasar); di sini hanya
// dicatat berapa yang ada di rak tiap satuan. Batch & kedaluwarsa tidak dipilah per rak.

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type rackUnit struct {
	UnitID          uuid.UUID `json:"unit_id"`
	UnitName        string    `json:"unit_name"`
	Multiplier      float64   `json:"multiplier"`
	Rack            string    `json:"rack"`
	StorageLocation string    `json:"storage_location"`
	Qty             float64   `json:"qty"` // dalam satuan ini
}

// rackUnits: satuan tiap obat (dasar lebih dulu, lalu dari isi terkecil) beserta rak & isi raknya.
// warehouses: id atau subquery gudang yang dijumlahkan.
func rackUnits(db *gorm.DB, products []models.Product, warehouses interface{}) (map[uuid.UUID][]rackUnit, error) {
	ids := make([]uuid.UUID, len(products))
	for i, p := range products {
		ids[i] = p.ID
	}
	var convs []models.UnitConversion
	var racks []models.UnitRack
	var stocks []models.RackStock
	var units []models.Unit
	if len(ids) == 0 {
		return nil, nil
	}
	if err := db.Where("product_id IN ?", ids).Find(&convs).Error; err != nil {
		return nil, err
	}
	if err := db.Where("product_id IN ?", ids).Find(&racks).Error; err != nil {
		return nil, err
	}
	if err := db.Where("product_id IN ? AND warehouse_id IN (?)", ids, warehouses).Find(&stocks).Error; err != nil {
		return nil, err
	}
	if err := db.Where("company_id = ?", products[0].CompanyID).Find(&units).Error; err != nil {
		return nil, err
	}
	name := map[uuid.UUID]string{}
	for _, u := range units {
		name[u.ID] = u.Name
	}
	type key struct{ p, u uuid.UUID }
	label, qty := map[key]models.UnitRack{}, map[key]float64{}
	for _, r := range racks {
		label[key{r.ProductID, r.UnitID}] = r
	}
	for _, s := range stocks {
		qty[key{s.ProductID, s.UnitID}] += s.Qty
	}
	out := map[uuid.UUID][]rackUnit{}
	for _, p := range products {
		if p.BaseUnitID == nil {
			continue
		}
		base := *p.BaseUnitID
		list := []rackUnit{{UnitID: base, UnitName: name[base], Multiplier: 1, Rack: p.Rack, StorageLocation: p.StorageLocation, Qty: qty[key{p.ID, base}]}}
		seen := map[uuid.UUID]bool{base: true}
		for _, c := range convs {
			if c.ProductID != p.ID || seen[c.FromUnitID] || c.Multiplier <= 0 {
				continue
			}
			seen[c.FromUnitID] = true
			l := label[key{p.ID, c.FromUnitID}]
			list = append(list, rackUnit{UnitID: c.FromUnitID, UnitName: name[c.FromUnitID], Multiplier: c.Multiplier, Rack: l.Rack, StorageLocation: l.StorageLocation,
				Qty: qty[key{p.ID, c.FromUnitID}] / c.Multiplier})
		}
		sort.SliceStable(list, func(i, j int) bool { return list[i].Multiplier < list[j].Multiplier })
		out[p.ID] = list
	}
	return out, nil
}

// rackContext: obat milik unit usaha ini & gudang yang boleh dilihat.
func rackContext(c *gin.Context, warehouseID string) (models.Product, models.Warehouse, error) {
	var p models.Product
	var wh models.Warehouse
	companyID := c.MustGet("company_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		return p, wh, docErr("Obat tidak valid")
	}
	if p, err = companyProduct(database.DB, companyID, id); err != nil {
		return p, wh, err
	}
	if p.BaseUnitID == nil {
		return p, wh, docErr("Obat ini belum punya satuan dasar")
	}
	q := database.DB.Where("id IN (?)", viewWarehouseIDs(c))
	if warehouseID != "" {
		q = q.Where("id = ?", warehouseID)
	}
	if err := q.Order("code").First(&wh).Error; err != nil {
		return p, wh, docErr("Gudang tidak ditemukan")
	}
	return p, wh, nil
}

// GET /products/:id/racks?warehouse_id=
func (h *MasterHandler) GetProductRacks(c *gin.Context) {
	p, wh, err := rackContext(c, c.Query("warehouse_id"))
	if !docResult(c, err) {
		return
	}
	units, err := rackUnits(database.DB, []models.Product{p}, []uuid.UUID{wh.ID})
	if !docResult(c, err) {
		return
	}
	var total float64
	database.DB.Model(&models.StockBalance{}).Where("warehouse_id = ? AND product_id = ?", wh.ID, p.ID).Select("COALESCE(SUM(qty), 0)").Scan(&total)
	placed := 0.0
	for _, u := range units[p.ID] {
		placed += u.Qty * u.Multiplier
	}
	var warehouses []models.Warehouse
	database.DB.Where("id IN (?)", viewWarehouseIDs(c)).Order("code").Find(&warehouses)
	utils.SendSuccess(c, "Rak obat", gin.H{"warehouse_id": wh.ID, "warehouses": warehouses, "units": units[p.ID], "total": total, "unplaced": math.Max(total-placed, 0)})
}

// lockBalance: saldo gudang dikunci supaya tidak bertabrakan dengan mutasi stok yang sedang berjalan.
func lockBalance(tx *gorm.DB, warehouseID, productID uuid.UUID) (float64, error) {
	var b models.StockBalance
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("warehouse_id = ? AND product_id = ?", warehouseID, productID).First(&b).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	return b.Qty, err
}

// PUT /products/:id/racks {warehouse_id, units:[{unit_id, rack, storage_location, qty}]} — simpan rak & isinya.
func (h *MasterHandler) SaveProductRacks(c *gin.Context) {
	var req struct {
		WarehouseID uuid.UUID  `json:"warehouse_id"`
		Units       []rackUnit `json:"units"`
	}
	if c.ShouldBindJSON(&req) != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", nil)
		return
	}
	p, wh, err := rackContext(c, req.WarehouseID.String())
	if !docResult(c, err) {
		return
	}
	known, err := rackUnits(database.DB, []models.Product{p}, []uuid.UUID{wh.ID})
	if !docResult(c, err) {
		return
	}
	mult := map[uuid.UUID]float64{}
	for _, u := range known[p.ID] {
		mult[u.UnitID] = u.Multiplier
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		total, err := lockBalance(tx, wh.ID, p.ID)
		if err != nil {
			return err
		}
		before, err := rackUnits(tx, []models.Product{p}, []uuid.UUID{wh.ID})
		if err != nil {
			return err
		}
		var after []rackUnit
		placed := 0.0
		for _, u := range req.Units {
			m, ok := mult[u.UnitID]
			if !ok || u.Qty < 0 {
				return docErr("Satuan atau jumlah tidak valid")
			}
			placed += u.Qty * m
		}
		if placed > math.Max(total, 0)+0.0001 {
			return docErr(fmt.Sprintf("Jumlah di rak (%g) melebihi stok gudang (%g) dalam satuan terkecil", placed, total))
		}
		if err := tx.Unscoped().Where("warehouse_id = ? AND product_id = ?", wh.ID, p.ID).Delete(&models.RackStock{}).Error; err != nil {
			return err
		}
		for _, u := range req.Units {
			rack, storage := clip(strings.TrimSpace(u.Rack), 100), clip(strings.TrimSpace(u.StorageLocation), 200)
			oldRack := ""
			for _, b := range before[p.ID] {
				if b.UnitID == u.UnitID {
					oldRack = b.Rack
				}
			}
			if !strings.EqualFold(strings.TrimSpace(oldRack), rack) {
				if err := checkRackMaster(tx, p.CompanyID, rack); err != nil {
					return err
				}
			}
			if u.UnitID == *p.BaseUnitID {
				if err := tx.Model(&models.Product{}).Where("id = ?", p.ID).Updates(map[string]interface{}{"rack": rack, "storage_location": storage}).Error; err != nil {
					return err
				}
			} else {
				if err := tx.Unscoped().Where("product_id = ? AND unit_id = ?", p.ID, u.UnitID).Delete(&models.UnitRack{}).Error; err != nil {
					return err
				}
				if err := tx.Create(&models.UnitRack{CompanyID: p.CompanyID, ProductID: p.ID, UnitID: u.UnitID, Rack: rack, StorageLocation: storage}).Error; err != nil {
					return err
				}
			}
			// baris kosong tetap disimpan bila raknya diisi, supaya barang keluar tahu rak satuan ini
			if u.Qty > 0 || rack != "" {
				if err := tx.Create(&models.RackStock{WarehouseID: wh.ID, ProductID: p.ID, UnitID: u.UnitID, Qty: u.Qty * mult[u.UnitID]}).Error; err != nil {
					return err
				}
			}
			var uname string
			for _, k := range known[p.ID] {
				if k.UnitID == u.UnitID {
					uname = k.UnitName
				}
			}
			after = append(after, rackUnit{UnitID: u.UnitID, UnitName: uname, Rack: rack, StorageLocation: storage, Qty: u.Qty})
		}
		return logRackEdits(tx, c, p, wh.ID, before[p.ID], after)
	})
	if !docResult(c, err) {
		return
	}
	utils.SendSuccess(c, "Rak disimpan", nil)
}

// POST /products/:id/racks/open {warehouse_id, unit_id} — buka 1 kemasan: pindah ke rak satuan yang lebih kecil.
func (h *MasterHandler) OpenProductPack(c *gin.Context) {
	var req struct {
		WarehouseID uuid.UUID `json:"warehouse_id"`
		UnitID      uuid.UUID `json:"unit_id"`
	}
	if c.ShouldBindJSON(&req) != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", nil)
		return
	}
	p, wh, err := rackContext(c, req.WarehouseID.String())
	if !docResult(c, err) {
		return
	}
	units, err := rackUnits(database.DB, []models.Product{p}, []uuid.UUID{wh.ID})
	if !docResult(c, err) {
		return
	}
	var from, to *rackUnit
	for i, u := range units[p.ID] {
		if u.UnitID == req.UnitID && i > 0 {
			from, to = &units[p.ID][i], &units[p.ID][i-1]
		}
	}
	if from == nil {
		utils.SendError(c, http.StatusBadRequest, "Satuan ini tidak bisa dibuka", nil)
		return
	}
	err = database.DB.Transaction(func(tx *gorm.DB) error {
		total, err := lockBalance(tx, wh.ID, p.ID)
		if err != nil {
			return err
		}
		var rows []models.RackStock
		if err := tx.Where("warehouse_id = ? AND product_id = ?", wh.ID, p.ID).Find(&rows).Error; err != nil {
			return err
		}
		qty := map[uuid.UUID]float64{}
		for _, r := range rows {
			qty[r.UnitID] += r.Qty
		}
		if qty[from.UnitID]+0.0001 < from.Multiplier {
			return docErr("Tidak ada " + from.UnitName + " utuh di rak")
		}
		qty[from.UnitID] -= from.Multiplier
		qty[to.UnitID] += from.Multiplier
		next := []models.RackStock{}
		for id, q := range qty {
			next = append(next, models.RackStock{WarehouseID: wh.ID, ProductID: p.ID, UnitID: id, Qty: q})
		}
		mult := map[uuid.UUID]float64{}
		for _, u := range units[p.ID] {
			mult[u.UnitID] = u.Multiplier
		}
		services.FitRacks(next, mult, total)
		if err := tx.Unscoped().Where("warehouse_id = ? AND product_id = ?", wh.ID, p.ID).Delete(&models.RackStock{}).Error; err != nil {
			return err
		}
		if err := tx.Create(&next).Error; err != nil {
			return err
		}
		return writeRackLog(tx, c, models.RackMovementLog{
			WarehouseID: wh.ID, ProductID: p.ID, Type: "BUKA_DUS", FromUnitID: from.UnitID, ToUnitID: to.UnitID,
			FromQty: 1, ToQty: from.Multiplier / to.Multiplier, Note: "Buka kemasan dari web (tanpa scan label)",
		})
	})
	if !docResult(c, err) {
		return
	}
	utils.SendSuccess(c, fmt.Sprintf("1 %s dibuka menjadi %g %s", from.UnitName, from.Multiplier/to.Multiplier, to.UnitName), nil)
}

// docResult: kirim pesan kesalahan bila ada; true = boleh lanjut.
func docResult(c *gin.Context, err error) bool {
	if err == nil {
		return true
	}
	var de docErr
	if errors.As(err, &de) {
		utils.SendError(c, http.StatusBadRequest, de.Error(), nil)
	} else {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memproses rak", err.Error())
	}
	return false
}
