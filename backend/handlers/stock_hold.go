package handlers

import (
	"fmt"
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
)

func holdsStock(fulfillmentStatus string) bool {
	switch fulfillmentStatus {
	case ffWaitPick, ffPicking, ffRevise, ffWaitChk, ffChecking:
		return true
	}
	return false
}

// checkStockHoldTx memastikan isi nota (sudah tersimpan di tx) masih tertutup stok yang belum ditahan nota lain.
// before = qty per obat sebelum diubah: obat yang jumlahnya tidak bertambah tidak diperiksa (nil = periksa semua).
// Mengembalikan pesan untuk Admin bila stok kurang.
func checkStockHoldTx(tx *gorm.DB, sale *models.Sale, before map[uuid.UUID]float64) (string, error) {
	need, err := services.SaleBaseQty(tx, sale.ID)
	if err != nil {
		return "", err
	}
	return stockShortMsg(tx, sale.WarehouseID, sale.ID, need, before)
}

// checkOrderStockTx: Pesanan Penjualan tidak boleh melebihi stok yang bisa dijual. Pesanan belum menahan stok;
// stok baru ditahan (dan diperiksa lagi) saat diproses ke Picker.
func checkOrderStockTx(tx *gorm.DB, so *models.SalesOrder) (string, error) {
	if so.WarehouseID == nil || *so.WarehouseID == uuid.Nil || isCancelledStatus(so.Status) {
		return "", nil
	}
	need, err := services.OrderBaseQty(tx, so.ID)
	if err != nil {
		return "", err
	}
	return stockShortMsg(tx, *so.WarehouseID, uuid.Nil, need, nil)
}

func stockShortMsg(tx *gorm.DB, warehouseID, exceptSaleID uuid.UUID, need, before map[uuid.UUID]float64) (string, error) {
	ids := make([]uuid.UUID, 0, len(need))
	for pid, q := range need {
		if before == nil || q > before[pid]+qtyEps {
			ids = append(ids, pid)
		}
	}
	if len(ids) == 0 {
		return "", nil
	}
	// Kunci saldo (urut, cegah deadlock): dua nota yang diproses bersamaan tidak bisa menahan stok yang sama
	var locked []models.StockBalance
	if err := tx.Raw("SELECT * FROM stock_balances WHERE warehouse_id = ? AND product_id IN ? ORDER BY product_id FOR UPDATE", warehouseID, ids).
		Scan(&locked).Error; err != nil {
		return "", err
	}
	stock := map[uuid.UUID]float64{}
	for _, b := range locked {
		stock[b.ProductID] += b.Qty
	}
	type batchSum struct {
		ProductID uuid.UUID
		Qty       float64
	}
	var bSums []batchSum
	tx.Raw("SELECT product_id, COALESCE(SUM(current_qty), 0) AS qty FROM product_batches WHERE deleted_at IS NULL AND warehouse_id = ? AND product_id IN ? GROUP BY product_id", warehouseID, ids).Scan(&bSums)
	batchTotal := map[uuid.UUID]float64{}
	for _, bs := range bSums {
		batchTotal[bs.ProductID] = bs.Qty
	}
	var products []models.Product
	if err := tx.Unscoped().Select("id, name").Where("id IN ?", ids).Order("name").Find(&products).Error; err != nil {
		return "", err
	}
	var short []string
	for _, p := range products {
		held, err := services.HeldQty(tx, warehouseID, p.ID, exceptSaleID)
		if err != nil {
			return "", err
		}
		expired, err := services.BlockedQty(tx, warehouseID, p.ID)
		if err != nil {
			return "", err
		}
		usable := min(stock[p.ID], batchTotal[p.ID])
		if free := usable - held - expired; free+qtyEps < need[p.ID] {
			info := ""
			if expired > 0 {
				info += fmt.Sprintf(", kedaluwarsa %g", expired)
			}
			if unbatched := stock[p.ID] - batchTotal[p.ID]; unbatched > qtyEps {
				info += fmt.Sprintf(", tanpa batch %g", unbatched)
			}
			short = append(short, fmt.Sprintf("- %s: diminta %g, bisa dijual %g (stok %g, ditahan nota lain %g%s)", p.Name, need[p.ID], max(free, 0), stock[p.ID], held, info))
		}
	}
	if len(short) == 0 {
		return "", nil
	}
	return "Stok yang bisa dijual tidak cukup:\n" + strings.Join(short, "\n") + "\nKurangi jumlahnya atau tunggu stok masuk.", nil
}

// attachStock mengisi stok, ditahan (di luar nota exceptSaleID), dan bisa dijual untuk tampilan form ubah.
func attachStock(p *models.Product, warehouseID, exceptSaleID uuid.UUID) {
	if p == nil || warehouseID == uuid.Nil {
		return
	}
	var qty, batchQty float64
	database.DB.Raw("SELECT COALESCE(SUM(qty), 0) FROM stock_balances WHERE warehouse_id = ? AND product_id = ?", warehouseID, p.ID).Scan(&qty)
	database.DB.Raw("SELECT COALESCE(SUM(current_qty), 0) FROM product_batches WHERE deleted_at IS NULL AND warehouse_id = ? AND product_id = ?", warehouseID, p.ID).Scan(&batchQty)
	held, _ := services.HeldQty(database.DB, warehouseID, p.ID, exceptSaleID)
	p.ExpiredStock, _ = services.BlockedQty(database.DB, warehouseID, p.ID)
	usable := min(qty, batchQty)
	p.Stock, p.TotalStock, p.HeldStock, p.AvailableStock = qty, qty, held, max(usable-held-p.ExpiredStock, 0)
}

// GET /sales/sellable-stock?warehouse_id=&product_ids=a,b&sale_id= — stok, ditahan & bisa dijual (satuan dasar) untuk form
// pesanan, penjualan, dan kasir. sale_id = faktur yang sedang diubah: jumlah miliknya sendiri tidak mengurangi stok yang bisa dipakai.
// units = isi satuan dasar per satuan lain (satuan yang tidak tercantum dihitung 1).
func (h *SalesHandler) GetSellableStock(c *gin.Context) {
	warehouseID, err := uuid.Parse(c.Query("warehouse_id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Gudang belum dipilih", nil)
		return
	}
	ids := []uuid.UUID{}
	for _, s := range strings.Split(c.Query("product_ids"), ",") {
		if id, err := uuid.Parse(strings.TrimSpace(s)); err == nil {
			ids = append(ids, id)
		}
	}
	type row struct {
		ProductID   uuid.UUID          `json:"product_id"`
		Stock       float64            `json:"stock"`
		Held        float64            `json:"held"`
		Expired     float64            `json:"expired"`
		Available   float64            `json:"available"`
		Units       map[string]float64 `json:"units"`
		UnitOptions []unitOption       `json:"unit_options"`
	}
	out := []row{}
	var products []models.Product
	if err := database.DB.Select("id, base_unit_id, selling_price").Where("company_id = ? AND id IN ?", c.MustGet("company_id").(uuid.UUID), ids).Find(&products).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat stok", err.Error())
		return
	}
	saleID, own := uuid.Nil, map[uuid.UUID]float64{}
	if id, err := uuid.Parse(c.Query("sale_id")); err == nil {
		var sale models.Sale
		if database.DB.Preload("Items").Where("id = ? AND company_id = ?", id, c.MustGet("company_id").(uuid.UUID)).First(&sale).Error == nil {
			saleID = sale.ID
			// Transaksi kasir yang diubah: stok lamanya dikembalikan dulu saat disimpan (updatePostedCashierSale)
			if sale.Type == "POS" && sale.Status == "POSTED" && sale.FulfillmentStatus == "" && sale.WarehouseID == warehouseID {
				for _, it := range sale.Items {
					own[it.ProductID] += it.Qty
				}
			}
		}
	}
	for i := range products {
		p := &products[i]
		attachStock(p, warehouseID, saleID)
		p.TotalStock += own[p.ID]
		p.AvailableStock = max(p.AvailableStock+own[p.ID], 0)
		r := row{ProductID: p.ID, Stock: p.TotalStock, Held: p.HeldStock, Expired: p.ExpiredStock, Available: p.AvailableStock, Units: map[string]float64{}}
		var conv []models.UnitConversion
		database.DB.Where("product_id = ? AND multiplier > 0", p.ID).Find(&conv)
		for _, u := range conv {
			r.Units[u.FromUnitID.String()] = ffUnitMultiplier(database.DB, p.ID, u.FromUnitID)
		}
		// Pilihan satuan untuk baris penjualan: satuan dasar (isi 1) + semua satuan konversi, lengkap dengan harga jualnya.
		if p.BaseUnitID != nil {
			var bu models.Unit
			if database.DB.Select("id, name").First(&bu, "id = ?", *p.BaseUnitID).Error == nil {
				r.UnitOptions = append(r.UnitOptions, unitOption{UnitID: bu.ID.String(), Name: bu.Name, Multiplier: 1, SellingPrice: p.SellingPrice})
			}
		}
		for _, u := range conv {
			var un models.Unit
			if database.DB.Select("id, name").First(&un, "id = ?", u.FromUnitID).Error != nil {
				continue
			}
			r.UnitOptions = append(r.UnitOptions, unitOption{UnitID: un.ID.String(), Name: un.Name, Multiplier: ffUnitMultiplier(database.DB, p.ID, u.FromUnitID), SellingPrice: u.SellingPrice})
		}
		sort.SliceStable(r.UnitOptions, func(i, j int) bool { return r.UnitOptions[i].Multiplier < r.UnitOptions[j].Multiplier })
		out = append(out, r)
	}
	utils.SendSuccess(c, "Stok bisa dijual", out)
}

// unitOption: satu satuan yang boleh dipilih pada baris penjualan (isi dalam satuan dasar dan harga jual satuan itu).
type unitOption struct {
	UnitID        string  `json:"unit_id"`
	Name          string  `json:"name"`
	Multiplier    float64 `json:"multiplier"`
	SellingPrice  float64 `json:"selling_price"`
	PurchasePrice float64 `json:"purchase_price,omitempty"`
}
