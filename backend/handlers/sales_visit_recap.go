package handlers

// Rekap kunjungan (check-in) per sales dalam satu bulan: tab Kunjungan di Insentif Sales.
// Admin / Keuangan melihat semua sales; akun sales hanya diri sendiri dan bawahannya.

import (
	"net/http"
	"sort"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type visitRow struct {
	SalesRepID uuid.UUID `json:"-"`
	CustomerID uuid.UUID `json:"customer_id"`
	Customer   string    `json:"customer"`
	VisitedAt  time.Time `json:"visited_at"`
	Note       string    `json:"note"`
	Latitude   *float64  `json:"latitude"`
	Longitude  *float64  `json:"longitude"`
	Accuracy   float64   `json:"accuracy"`
	Address    string    `json:"address"`
}

type heldOutlet struct {
	SalesRepID  uuid.UUID  `json:"-"`
	CustomerID  uuid.UUID  `json:"customer_id"`
	Customer    string     `json:"customer"`
	LastVisitAt *time.Time `json:"last_visit_at"` // oleh siapa pun, sepanjang waktu
}

type visitRecapRow struct {
	ID         uuid.UUID `json:"id"`
	Name       string    `json:"name"`
	Level      string    `json:"level"`
	ParentName string    `json:"parent_name"`
	HasLogin   bool      `json:"has_login"` // tanpa akun login tidak bisa check-in
	Visits     int       `json:"visits"`
	Outlets    int       `json:"outlets"` // outlet berbeda yang dikunjungi
	Days       int       `json:"days"`    // hari yang ada kunjungannya
	NoLocation int       `json:"no_location"`
	Held       int       `json:"held"`        // outlet pegangan saat ini
	NotVisited int       `json:"not_visited"` // outlet pegangan yang tidak dikunjungi sales ini di bulan itu
}

// GET /sales-incentive/visit-recap?period=YYYY-MM&rep_id= — tanpa rep_id: ringkasan per sales;
// dengan rep_id: daftar kunjungan dan outlet pegangan yang belum dikunjungi.
func (h *SalesHandler) IncentiveVisitRecap(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	scope := salesScopeOf(c)
	if scope == nil && denyIncentiveAdmin(c) {
		return
	}
	period := defaultPeriod(c)
	start, end, err := parsePeriod(period)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	var repID uuid.UUID
	if v := c.Query("rep_id"); v != "" {
		if repID, err = uuid.Parse(v); err != nil || (scope != nil && !scope.hasRep(repID)) {
			utils.SendError(c, http.StatusForbidden, "Sales ini bukan Anda atau tim Anda", nil)
			return
		}
	}

	visits := []visitRow{}
	if err := database.DB.Raw(`SELECT v.sales_rep_id, v.customer_id, COALESCE(c.name, '') AS customer, v.visited_at, v.note, v.latitude, v.longitude, v.accuracy, v.address
		FROM customer_visits v LEFT JOIN customers c ON c.id = v.customer_id
		WHERE v.company_id = ? AND v.deleted_at IS NULL AND v.sales_rep_id IS NOT NULL AND v.visited_at >= ? AND v.visited_at < ?
		ORDER BY v.visited_at DESC`, companyID, start, end).Scan(&visits).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat kunjungan", err.Error())
		return
	}
	held := []heldOutlet{}
	if err := database.DB.Raw(`SELECT c.sales_rep_id, c.id AS customer_id, c.name AS customer,
			(SELECT MAX(v.visited_at) FROM customer_visits v WHERE v.customer_id = c.id AND v.deleted_at IS NULL) AS last_visit_at
		FROM customers c WHERE c.company_id = ? AND c.deleted_at IS NULL AND c.sales_rep_id IS NOT NULL ORDER BY c.name`, companyID).Scan(&held).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat outlet", err.Error())
		return
	}

	// outlet yang dikunjungi tiap sales
	seen := map[uuid.UUID]map[uuid.UUID]bool{}
	for _, v := range visits {
		if seen[v.SalesRepID] == nil {
			seen[v.SalesRepID] = map[uuid.UUID]bool{}
		}
		seen[v.SalesRepID][v.CustomerID] = true
	}

	if repID != uuid.Nil {
		list, missed := []visitRow{}, []heldOutlet{}
		for _, v := range visits {
			if v.SalesRepID == repID {
				list = append(list, v)
			}
		}
		for _, o := range held {
			if o.SalesRepID == repID && !seen[repID][o.CustomerID] {
				missed = append(missed, o)
			}
		}
		utils.SendSuccess(c, "Rincian kunjungan", gin.H{"period": period, "visits": list, "not_visited": missed})
		return
	}

	var reps []models.SalesRepresentative
	database.DB.Unscoped().Where("company_id = ?", companyID).Find(&reps)
	names := map[uuid.UUID]string{}
	for _, r := range reps {
		names[r.ID] = r.Name
	}
	agg := map[uuid.UUID]*visitRecapRow{}
	days := map[uuid.UUID]map[string]bool{}
	for _, r := range reps {
		if scope != nil && !scope.hasRep(r.ID) {
			continue
		}
		// sales nonaktif / terhapus hanya tampil bila punya kunjungan di bulan itu
		if (r.DeletedAt.Valid || !r.IsActive) && len(seen[r.ID]) == 0 {
			continue
		}
		row := &visitRecapRow{ID: r.ID, Name: r.Name, Level: normSalesLevel(r.Level), HasLogin: r.UserID != nil, Outlets: len(seen[r.ID])}
		if r.ParentID != nil {
			row.ParentName = names[*r.ParentID]
		}
		agg[r.ID], days[r.ID] = row, map[string]bool{}
	}
	for _, v := range visits {
		row := agg[v.SalesRepID]
		if row == nil {
			continue
		}
		row.Visits++
		days[v.SalesRepID][v.VisitedAt.In(time.Local).Format("2006-01-02")] = true
		if v.Latitude == nil {
			row.NoLocation++
		}
	}
	for _, o := range held {
		row := agg[o.SalesRepID]
		if row == nil {
			continue
		}
		row.Held++
		if !seen[o.SalesRepID][o.CustomerID] {
			row.NotVisited++
		}
	}
	rows := make([]*visitRecapRow, 0, len(agg))
	for id, row := range agg {
		row.Days = len(days[id])
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Visits != rows[j].Visits {
			return rows[i].Visits > rows[j].Visits
		}
		return rows[i].Name < rows[j].Name
	})
	utils.SendSuccess(c, "Rekap kunjungan", gin.H{"period": period, "rows": rows})
}
