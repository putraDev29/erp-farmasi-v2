package handlers

// Menu Laporan: setiap laporan punya kuerinya sendiri (report_menu_*.go) dan dihitung di server,
// sehingga pratinjau, cetak, dan ekspor memakai angka yang sama.

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm/clause"
)

// menuSub: satu pilihan di dalam laporan. build menyusun SELECT; alias kolom = judul kolom,
// awalan "+" pada alias = kolom dijumlahkan di baris TOTAL.
type menuSub struct {
	Name  string `json:"name"`
	Chart bool   `json:"chart"` // kolom pertama = label, kolom terakhir = nilai grafik
	Note  string `json:"-"`
	build func(r *menuCtx, b *sqlBuf)
}

type menuReport struct {
	ID      string    `json:"id"`
	Tab     string    `json:"tab"`
	Title   string    `json:"title"`
	Desc    string    `json:"description"`
	Href    string    `json:"href,omitempty"`
	Filters []string  `json:"filters"` // filter yang benar-benar dipakai laporan ini
	Range   string    `json:"range"`   // rentang awal: bulan berjalan (kosong), quarter, atau year
	Subs    []menuSub `json:"subs"`
	mods    []string  // modul yang boleh membuka (salah satu cukup)
	sales   bool      // boleh untuk akun sales (data disaring ke miliknya & tim)
	only    string    // PBF / APOTEK
}

type sqlBuf struct {
	s    strings.Builder
	args []interface{}
}

func (b *sqlBuf) add(sql string, args ...interface{}) *sqlBuf {
	b.s.WriteString(" " + sql)
	b.args = append(b.args, args...)
	return b
}

type menuCtx struct {
	c         *gin.Context
	companyID uuid.UUID
	branches  []uuid.UUID
	start     string
	end       string
	cost      bool // boleh melihat harga pokok
	scope     *salesScope
}

func (r *menuCtx) q(key string) string { return strings.TrimSpace(r.c.Query(key)) }

// doc: batas unit, cabang, periode, dan nomor transaksi untuk tabel transaksi beralias a.
func (r *menuCtx) doc(b *sqlBuf, a, noCol string) *sqlBuf {
	r.unit(b, a)
	r.period(b, a+".date")
	if noCol != "" {
		r.numbers(b, a+"."+noCol)
	}
	return b
}

func (r *menuCtx) unit(b *sqlBuf, a string) *sqlBuf {
	return b.add(a+".deleted_at IS NULL AND "+a+".company_id = ? AND "+a+".branch_id IN ?", r.companyID, r.branches)
}

func (r *menuCtx) period(b *sqlBuf, col string) *sqlBuf {
	return b.add("AND "+col+" >= ? AND "+col+" <= ?", r.start, r.end)
}

func (r *menuCtx) numbers(b *sqlBuf, col string) *sqlBuf {
	if v := r.q("from_no"); v != "" {
		b.add("AND "+col+" >= ?", v)
	}
	if v := r.q("to_no"); v != "" {
		b.add("AND "+col+" <= ?", v)
	}
	return b
}

func (r *menuCtx) warehouse(b *sqlBuf, cols ...string) *sqlBuf {
	id, err := uuid.Parse(r.q("warehouse_id"))
	if err != nil {
		return b
	}
	parts := make([]string, len(cols))
	args := make([]interface{}, len(cols))
	for i, col := range cols {
		parts[i], args[i] = col+" = ?", id
	}
	return b.add("AND ("+strings.Join(parts, " OR ")+")", args...)
}

// like: filter ketikan bebas, cocok di salah satu kolom.
func (r *menuCtx) like(b *sqlBuf, key string, cols ...string) *sqlBuf {
	v := r.q(key)
	if v == "" {
		return b
	}
	v = "%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(v) + "%"
	parts := make([]string, len(cols))
	args := make([]interface{}, len(cols))
	for i, col := range cols {
		parts[i], args[i] = col+" ILIKE ?", v
	}
	return b.add("AND ("+strings.Join(parts, " OR ")+")", args...)
}

func (r *menuCtx) item(b *sqlBuf) *sqlBuf {
	r.like(b, "item", "p.code", "p.name", "p.barcode")
	return r.like(b, "category", "cat.name")
}

func (r *menuCtx) scoped(b *sqlBuf, cond func(*salesScope) clause.Expr) *sqlBuf {
	if r.scope != nil {
		b.add("AND ?", cond(r.scope))
	}
	return b
}

// costCols: kolom harga pokok hanya untuk yang berhak.
func (r *menuCtx) costCols(s string) string {
	if r.cost {
		return s
	}
	return ""
}

type menuTable struct {
	Headers []string
	Kinds   []string // text / number
	Rows    [][]interface{}
	Totals  []interface{} // nil = kolom tidak dijumlahkan
}

func (r *menuCtx) run(sub menuSub) (*menuTable, error) {
	b := &sqlBuf{}
	sub.build(r, b)
	rows, err := database.DB.Raw(b.s.String(), b.args...).Rows()
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	types, err := rows.ColumnTypes()
	if err != nil {
		return nil, err
	}
	t := &menuTable{Rows: [][]interface{}{}}
	sums := make([]float64, len(types))
	summed := make([]bool, len(types))
	anySum := false
	for i, ct := range types {
		name, kind := ct.Name(), "text"
		switch ct.DatabaseTypeName() {
		case "NUMERIC", "INT2", "INT4", "INT8", "FLOAT4", "FLOAT8":
			kind = "number"
		}
		if strings.HasPrefix(name, "+") {
			name, summed[i], anySum = name[1:], true, true
		}
		t.Headers = append(t.Headers, name)
		t.Kinds = append(t.Kinds, kind)
	}
	for rows.Next() {
		vals := make([]interface{}, len(types))
		ptrs := make([]interface{}, len(types))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		for i, v := range vals {
			vals[i] = menuCell(v, t.Kinds[i])
			if n, ok := vals[i].(float64); ok && summed[i] {
				sums[i] += n
			}
		}
		t.Rows = append(t.Rows, vals)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if anySum && len(t.Rows) > 0 {
		t.Totals = make([]interface{}, len(types))
		for i := range sums {
			if summed[i] {
				t.Totals[i] = round4(sums[i])
			}
		}
	}
	return t, nil
}

func menuCell(v interface{}, kind string) interface{} {
	if b, ok := v.([]byte); ok {
		v = string(b)
	}
	if kind == "number" {
		n, err := strconv.ParseFloat(fmt.Sprint(v), 64)
		if v == nil || err != nil {
			return nil
		}
		return round4(n)
	}
	switch x := v.(type) {
	case nil:
		return "-"
	case time.Time:
		return x.Local().Format("02/01/2006")
	case bool:
		if x {
			return "Ya"
		}
		return "Tidak"
	case string:
		if strings.TrimSpace(x) == "" {
			return "-"
		}
		return x
	}
	return fmt.Sprint(v)
}

func menuAllowed(c *gin.Context, rep *menuReport, business string) bool {
	if rep.only != "" && rep.only != business {
		return false
	}
	if salesScopeOf(c) != nil && !rep.sales {
		return false
	}
	return isSuperOrOwner(c) || allowed(permsForRoles(ctxRoles(c)), rep.mods, "open")
}

// menuBusiness: jenis unit usaha (PBF / APOTEK) dan namanya.
func menuBusiness(c *gin.Context) (string, string) {
	var co models.Company
	database.DB.Select("name", "business_type").First(&co, "id = ?", c.MustGet("company_id").(uuid.UUID))
	if strings.EqualFold(co.BusinessType, "APOTEK") {
		return "APOTEK", co.Name
	}
	return "PBF", co.Name
}

// GetReportMenu: GET /reports/menu — laporan yang boleh dibuka pengguna ini.
func (h *ReportHandler) GetReportMenu(c *gin.Context) {
	business, _ := menuBusiness(c)
	list := []*menuReport{}
	for i := range menuReports {
		if menuAllowed(c, &menuReports[i], business) {
			list = append(list, &menuReports[i])
		}
	}
	utils.SendSuccess(c, "Menu laporan", gin.H{"tabs": menuTabs, "reports": list})
}

func menuDate(s string, fallback time.Time) (string, error) {
	if s == "" {
		return fallback.Format("2006-01-02"), nil
	}
	if _, err := time.ParseInLocation("2006-01-02", s, time.Local); err != nil {
		return "", err
	}
	return s, nil
}

// GetReportMenuData: GET /reports/menu/:id?sub=0&start_date=&end_date=&...
func (h *ReportHandler) GetReportMenuData(c *gin.Context) {
	business, company := menuBusiness(c)
	var rep *menuReport
	for i := range menuReports {
		if menuReports[i].ID == c.Param("id") && menuReports[i].Href == "" {
			rep = &menuReports[i]
		}
	}
	if rep == nil {
		utils.SendError(c, http.StatusNotFound, "Laporan tidak ditemukan", nil)
		return
	}
	if !menuAllowed(c, rep, business) {
		utils.SendError(c, http.StatusForbidden, "Anda tidak punya hak membuka laporan ini", nil)
		return
	}
	idx, err := strconv.Atoi(c.DefaultQuery("sub", "0"))
	if err != nil || idx < 0 || idx >= len(rep.Subs) {
		utils.SendError(c, http.StatusBadRequest, "Pilihan laporan tidak dikenal", nil)
		return
	}
	now := time.Now()
	start, err1 := menuDate(c.Query("start_date"), time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.Local))
	end, err2 := menuDate(c.Query("end_date"), now)
	if err1 != nil || err2 != nil {
		utils.SendError(c, http.StatusBadRequest, "Tanggal tidak valid", nil)
		return
	}
	for _, f := range rep.Filters {
		if f == "date" && start > end {
			utils.SendError(c, http.StatusBadRequest, "Tanggal awal melebihi tanggal akhir", nil)
			return
		}
	}
	r := &menuCtx{
		c: c, companyID: c.MustGet("company_id").(uuid.UUID), branches: viewBranchIDs(c),
		start: start, end: inclusiveEndDate(end) + ".999999", scope: salesScopeOf(c),
	}
	r.cost = isSuperOrOwner(c) || allowed(permsForRoles(ctxRoles(c)), menuCostModules, "open")
	sub := rep.Subs[idx]
	t, err := r.run(sub)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menghitung laporan", err.Error())
		return
	}
	var branches []string
	database.DB.Model(&models.Branch{}).Where("id IN ?", r.branches).Order("name").Pluck("name", &branches)
	utils.SendSuccess(c, rep.Title, gin.H{
		"headers": t.Headers, "kinds": t.Kinds, "rows": t.Rows, "totals": t.Totals, "note": sub.Note,
		"start_date": start, "end_date": end, "company": company, "branches": strings.Join(branches, ", "),
	})
}
