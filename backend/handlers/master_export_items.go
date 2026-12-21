package handlers

import (
	"fmt"
	"net/http"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
)

var exportClassLabel = map[string]string{
	"OBAT_BEBAS": "Obat Bebas", "OBAT_BEBAS_TERBATAS": "Obat Bebas Terbatas", "OBAT_KERAS": "Obat Keras", "PSIKOTROPIKA": "Psikotropika",
	"NARKOTIKA": "Narkotika", "PREKURSOR": "Prekursor", "OOT": "OOT", "OBAT_KHUSUS_RS": "Obat Khusus RS", "ALKES": "Alkes", "BMHP": "BMHP", "BAHAN_BAKU": "Bahan Baku",
}

var exportChannelLabel = map[string]string{"ALL": "Semua", "PBF_ONLY": "Khusus PBF", "APOTEK_ONLY": "Khusus Apotek"}

// GET /products/export — seluruh master obat dalam format impor "Item Level" ERP (satu baris per satuan).
// File ini bisa diimpor kembali (Pengaturan > Import Data > Item Level) tanpa diubah.
func (h *MasterHandler) ExportProducts(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	type unitRow struct {
		ProductID   uuid.UUID
		Code        string
		Name        string
		UnitID      uuid.UUID
		UnitName    string
		Isi         float64
		Barcode     string
		Weight      float64
		Class       string
		NIE         string
		Jenis       string
		Merek       string
		Supplier    string
		Channel     string
		Rack        string
		MinStock    float64
		Buy         float64
		Sell        float64
		PricingType string
	}
	var rows []unitRow
	err := database.DB.Raw(`SELECT * FROM (
		SELECT p.id AS product_id, p.code, p.name, p.base_unit_id AS unit_id, COALESCE(u.name, '') AS unit_name, 1::float AS isi, COALESCE(p.barcode, '') AS barcode,
			p.weight, p.drug_classification AS class, COALESCE(p.bpom_number, '') AS nie, COALESCE(ca.name, '') AS jenis, COALESCE(b.name, '') AS merek, COALESCE(s.name, '') AS supplier,
			p.distribution_channel AS channel, COALESCE(p.rack, '') AS rack, p.min_stock, p.purchase_price AS buy, p.selling_price AS sell, p.pricing_type, 0 AS ord
		FROM products p LEFT JOIN units u ON u.id = p.base_unit_id LEFT JOIN categories ca ON ca.id = p.category_id LEFT JOIN brands b ON b.id = p.brand_id LEFT JOIN suppliers s ON s.id = p.supplier_id
		WHERE p.company_id = @c AND p.deleted_at IS NULL
		UNION ALL
		SELECT p.id, p.code, p.name, uc.from_unit_id, COALESCE(u.name, ''), uc.multiplier::float, COALESCE(uc.barcode, ''), 0, '', '', '', '', '', '', '', 0, uc.purchase_price, uc.selling_price, p.pricing_type, 1
		FROM unit_conversions uc JOIN products p ON p.id = uc.product_id LEFT JOIN units u ON u.id = uc.from_unit_id
		WHERE p.company_id = @c AND p.deleted_at IS NULL AND uc.deleted_at IS NULL
	) x ORDER BY x.code, x.ord, x.isi`, map[string]interface{}{"c": companyID}).Scan(&rows).Error
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil data obat", err.Error())
		return
	}
	var pr []struct {
		ProductID uuid.UUID
		UnitID    uuid.UUID
		TierIndex int
		Price     float64
	}
	if err := database.DB.Raw(`SELECT pp.product_id, pp.unit_id, pp.tier_index, pp.price FROM product_prices pp JOIN products p ON p.id = pp.product_id
		WHERE p.company_id = ? AND pp.deleted_at IS NULL AND pp.price_type = 'LEVEL' AND pp.customer_group_id IS NULL AND pp.tier_index BETWEEN 1 AND 6`, companyID).Scan(&pr).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil harga", err.Error())
		return
	}
	type key struct{ p, u uuid.UUID }
	level := map[key][7]float64{}
	for _, x := range pr {
		v := level[key{x.ProductID, x.UnitID}]
		v[x.TierIndex] = x.Price
		level[key{x.ProductID, x.UnitID}] = v
	}

	heads := []string{"Kode Item", "Nama Item", "Satuan", "Isi", "Barcode", "Berat (gram)", "Golongan Obat", "No. Izin Edar (NIE)", "Jenis", "Merek", "Supplier", "Saluran", "Rak", "Stok Minimum", "Harga Beli",
		"Harga Level 1", "Harga Level 2", "Harga Level 3", "Harga Level 4", "Harga Level 5", "Harga Level 6"}
	f := excelize.NewFile()
	text, _ := f.NewStyle(&excelize.Style{NumFmt: 49}) // @ : barcode panjang tidak boleh menjadi angka ilmiah
	// Importer membatasi 1000 item (dan 5000 baris) per sheet: file dipecah jadi beberapa sheet, impor satu per satu.
	const maxItems, maxLines = 1000, 4500
	sheetN, sh, n, items := 0, "", 0, 0
	newSheet := func() {
		sheetN++
		sh = fmt.Sprintf("Item Level %d", sheetN)
		_, _ = f.NewSheet(sh)
		for i, hd := range heads {
			cell, _ := excelize.CoordinatesToCellName(i+1, 1)
			_ = f.SetCellValue(sh, cell, hd)
		}
		_ = f.SetPanes(sh, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})
		n, items = 1, 0
	}
	newSheet()
	var prev uuid.UUID
	lines := 0
	for _, r := range rows {
		if r.ProductID != prev {
			if items >= maxItems || lines >= maxLines {
				newSheet()
				lines = 0
			}
			items++
			prev = r.ProductID
		}
		n++
		lines++
		lv := level[key{r.ProductID, r.UnitID}]
		if lv == [7]float64{} && r.PricingType != "LEVEL" {
			lv[1] = r.Sell // item satu harga / satuan: jual tersimpan di kolom harga biasa
		}
		vals := []interface{}{r.Code, r.Name, r.UnitName, r.Isi, r.Barcode}
		if r.Isi == 1 && r.Class != "" { // baris satuan terkecil memuat data item
			var weight interface{} // berat 0 = belum diisi: dikosongkan agar file ini tetap bisa diimpor kembali
			if r.Weight > 0 {
				weight = r.Weight
			}
			vals = append(vals, weight, exportClassLabel[r.Class], r.NIE, r.Jenis, r.Merek, r.Supplier, exportChannelLabel[r.Channel], r.Rack, r.MinStock)
		} else {
			vals = append(vals, nil, nil, nil, nil, nil, nil, nil, nil, nil)
		}
		vals = append(vals, r.Buy, lv[1], lv[2], lv[3], lv[4], lv[5], lv[6])
		for j, v := range vals {
			if v == nil {
				continue
			}
			cell, _ := excelize.CoordinatesToCellName(j+1, n)
			if j == 4 {
				_ = f.SetCellStyle(sh, cell, cell, text)
			}
			if s, ok := v.(string); ok && s == "" {
				continue
			}
			_ = f.SetCellValue(sh, cell, v)
		}
	}
	_ = f.DeleteSheet("Sheet1")
	buf, err := f.WriteToBuffer()
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat file", err.Error())
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="master-obat-%s.xlsx"`, time.Now().Format("20060102")))
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}
