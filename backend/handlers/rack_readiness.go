package handlers

// Laporan kesiapan isi ulang rak: obat bersatuan banyak yang belum bisa memicu tugas isi ulang, beserta alasannya.
// Aturannya sama dengan services.PlanReplenish: satuan eceran harus punya nama rak dan isi satuan di atasnya
// harus kelipatan bulat. Tanpa laporan ini, pengaturan yang kurang tidak terlihat (tugas diam-diam tidak pernah muncul).

import (
	"fmt"
	"math"
	"net/http"
	"sort"
	"strings"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type readinessUnit struct {
	Name string  `json:"name"`
	Mult float64 `json:"mult"`
	Rack string  `json:"rack"`
}

type readinessRow struct {
	ProductID   uuid.UUID       `json:"product_id"`
	ProductCode string          `json:"product_code"`
	ProductName string          `json:"product_name"`
	Stock       float64         `json:"stock"` // satuan dasar, gudang yang boleh dilihat
	Units       []readinessUnit `json:"units"`
	Issues      []string        `json:"issues"`
}

// rackReadiness menilai satu obat. units terurut dari isi terkecil. Mengembalikan alasan yang menghalangi (kosong = siap).
func rackReadiness(units []readinessUnit) []string {
	var issues []string
	active := 0
	for i := 0; i+1 < len(units); i++ {
		u, src := units[i], units[i+1]
		if src.Mult <= u.Mult {
			issues = append(issues, fmt.Sprintf("Isi %s (%g) sama dengan atau lebih kecil dari %s (%g), periksa konversi satuan", src.Name, src.Mult, u.Name, u.Mult))
			continue
		}
		if strings.TrimSpace(u.Rack) == "" {
			continue
		}
		ratio := src.Mult / u.Mult
		if math.Abs(ratio-math.Round(ratio)) > 1e-6 || ratio < 2 {
			issues = append(issues, fmt.Sprintf("Isi %s tidak habis dibagi %s (%g : %g), perbaiki konversi satuan", src.Name, u.Name, src.Mult, u.Mult))
			continue
		}
		active++
	}
	if active == 0 && len(issues) == 0 {
		var names []string
		for _, u := range units[:len(units)-1] {
			names = append(names, u.Name)
		}
		issues = append(issues, "Belum ada nama rak untuk satuan eceran ("+strings.Join(names, " / ")+"), isi di master item")
	}
	return issues
}

// GET /rack-tasks/readiness — obat bersatuan banyak yang belum siap, diurutkan dari stok terbanyak.
func RackReadiness(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	var products []models.Product
	if err := database.DB.Where("company_id = ? AND is_active = true AND base_unit_id IS NOT NULL", companyID).Find(&products).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membaca obat", err.Error())
		return
	}
	ids := make([]uuid.UUID, len(products))
	for i, p := range products {
		ids[i] = p.ID
	}
	var convs []models.UnitConversion
	var racks []models.UnitRack
	var unitRows []models.Unit
	database.DB.Where("product_id IN ?", ids).Find(&convs)
	database.DB.Where("product_id IN ?", ids).Find(&racks)
	database.DB.Select("id", "name").Where("company_id = ?", companyID).Find(&unitRows)
	name := map[uuid.UUID]string{}
	for _, u := range unitRows {
		name[u.ID] = u.Name
	}
	type key struct{ p, u uuid.UUID }
	rackOf := map[key]string{}
	for _, r := range racks {
		rackOf[key{r.ProductID, r.UnitID}] = r.Rack
	}
	convOf := map[uuid.UUID][]models.UnitConversion{}
	for _, cv := range convs {
		convOf[cv.ProductID] = append(convOf[cv.ProductID], cv)
	}
	var stocks []struct {
		ProductID uuid.UUID
		Qty       float64
	}
	database.DB.Raw(`SELECT product_id, COALESCE(SUM(qty), 0) AS qty FROM stock_balances WHERE warehouse_id IN (?) GROUP BY product_id`, viewWarehouseIDs(c)).Scan(&stocks)
	stockOf := map[uuid.UUID]float64{}
	for _, s := range stocks {
		stockOf[s.ProductID] = s.Qty
	}

	rows := []readinessRow{}
	multi, ready := 0, 0
	for _, p := range products {
		units := []readinessUnit{{Name: name[*p.BaseUnitID], Mult: 1, Rack: p.Rack}}
		seen := map[uuid.UUID]bool{*p.BaseUnitID: true}
		for _, cv := range convOf[p.ID] {
			if seen[cv.FromUnitID] || cv.Multiplier <= 0 {
				continue
			}
			seen[cv.FromUnitID] = true
			units = append(units, readinessUnit{Name: name[cv.FromUnitID], Mult: cv.Multiplier, Rack: rackOf[key{p.ID, cv.FromUnitID}]})
		}
		if len(units) < 2 {
			continue // satuan tunggal: tidak ada yang bisa dibuka
		}
		multi++
		sort.SliceStable(units, func(i, j int) bool { return units[i].Mult < units[j].Mult })
		issues := rackReadiness(units)
		if len(issues) == 0 {
			ready++
			continue
		}
		rows = append(rows, readinessRow{ProductID: p.ID, ProductCode: p.Code, ProductName: p.Name, Stock: stockOf[p.ID], Units: units, Issues: issues})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Stock != rows[j].Stock {
			return rows[i].Stock > rows[j].Stock
		}
		return rows[i].ProductName < rows[j].ProductName
	})
	utils.SendSuccess(c, "Kesiapan isi ulang rak", gin.H{"multi_unit": multi, "ready": ready, "not_ready": len(rows), "rows": rows})
}
