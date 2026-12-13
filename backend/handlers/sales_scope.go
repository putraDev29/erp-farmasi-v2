package handlers

// Batas data akun Sales / SPV / Manager. Berlaku sama di web ERP dan aplikasi HP karena dicek di server:
//   Sales   : pelanggan & penjualan miliknya sendiri
//   SPV     : miliknya sendiri + sales di bawahnya
//   Manager : miliknya sendiri + SPV dan sales di bawahnya
// Level & bawahan mengikuti Master > Sales (kolom Level dan Atasan) lewat akun login yang dihubungkan.
//
// Pemilik faktur   : sales di faktur; bila kosong, sales penanggung jawab pelanggan (sama dengan hitungan insentif).
// Pemilik pelanggan: sales penanggung jawab, atau satu-satunya sales di wilayahnya. Pelanggan yang belum punya
// penanggung jawab hanya terlihat oleh sales yang pernah membuat pesanan / faktur untuknya.

import (
	"net/http"
	"strings"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm/clause"
)

type salesScope struct {
	companyID uuid.UUID
	userID    uuid.UUID
	rep       *models.SalesRepresentative // nil bila akun belum dihubungkan ke Master Sales
	reps      []uuid.UUID                 // sales yang datanya boleh dilihat
	users     []uuid.UUID                 // akun login sales tersebut
	terrs     []uuid.UUID                 // wilayah yang dipegang sales tersebut
	terrsAll  []uuid.UUID                 // semua wilayah yang punya satu sales penanggung jawab
	hasTeam   bool
}

// newSalesScope: batas data akun login. team=false hanya data diri sendiri.
func newSalesScope(companyID, userID uuid.UUID, team bool) *salesScope {
	s := scopeFrom(companyID, team, func(r *models.SalesRepresentative) bool { return r.UserID != nil && *r.UserID == userID })
	s.userID = userID
	if s.rep == nil {
		s.users = []uuid.UUID{userID} // belum dihubungkan: hanya pesanan buatannya
	}
	return s
}

// repScope: batas data satu sales (tanpa bawahannya).
func repScope(companyID, repID uuid.UUID) *salesScope {
	return scopeFrom(companyID, false, func(r *models.SalesRepresentative) bool { return r.ID == repID })
}

func scopeFrom(companyID uuid.UUID, team bool, isRoot func(*models.SalesRepresentative) bool) *salesScope {
	s := &salesScope{companyID: companyID, reps: []uuid.UUID{}, users: []uuid.UUID{}, terrs: []uuid.UUID{}, terrsAll: []uuid.UUID{}}
	var all []models.SalesRepresentative
	database.DB.Where("company_id = ?", companyID).Find(&all)
	kids := map[uuid.UUID][]int{}
	terrReps := map[uuid.UUID][]uuid.UUID{}
	root := -1
	for i := range all {
		r := &all[i]
		if root < 0 && isRoot(r) {
			root = i
		}
		if r.ParentID != nil {
			kids[*r.ParentID] = append(kids[*r.ParentID], i)
		}
		if r.IsActive && r.TerritoryID != nil && normSalesLevel(r.Level) == models.SalesLevelSales {
			terrReps[*r.TerritoryID] = append(terrReps[*r.TerritoryID], r.ID)
		}
	}
	if root < 0 {
		return s
	}
	s.rep = &all[root]
	s.hasTeam = len(kids[s.rep.ID]) > 0
	seen := map[uuid.UUID]bool{}
	var walk func(i int)
	walk = func(i int) {
		r := all[i]
		if seen[r.ID] {
			return
		}
		seen[r.ID] = true
		s.reps = append(s.reps, r.ID)
		if r.UserID != nil {
			s.users = append(s.users, *r.UserID)
		}
		if !team {
			return
		}
		for _, k := range kids[r.ID] {
			walk(k)
		}
	}
	walk(root)
	for t, ids := range terrReps {
		if len(ids) != 1 {
			continue
		}
		s.terrsAll = append(s.terrsAll, t)
		if seen[ids[0]] {
			s.terrs = append(s.terrs, t)
		}
	}
	return s
}

// salesScopeOf: batas data akun yang login; nil = tidak dibatasi (bukan akun sales).
func salesScopeOf(c *gin.Context) *salesScope {
	if v, ok := c.Get("sales_scope"); ok {
		s, _ := v.(*salesScope)
		return s
	}
	var s *salesScope
	if isUserSales(c) && !isSystemAdmin(c) {
		s = newSalesScope(c.MustGet("company_id").(uuid.UUID), c.MustGet("user_id").(uuid.UUID), true)
	}
	c.Set("sales_scope", s)
	return s
}

// queryScope: ?scope=me mempersempit ke data sendiri (pilihan "Saya" / "Tim" di layar SPV & Manager).
func queryScope(c *gin.Context) *salesScope {
	s := salesScopeOf(c)
	if s != nil && c.Query("scope") == "me" {
		return newSalesScope(s.companyID, s.userID, false)
	}
	return s
}

func (s *salesScope) hasRep(id uuid.UUID) bool {
	for _, r := range s.reps {
		if r == id {
			return true
		}
	}
	return false
}

// owned: subquery pelanggan yang penanggung jawabnya ada di batas ini.
func (s *salesScope) owned() clause.Expr {
	return clause.Expr{SQL: `(SELECT c0.id FROM customers c0 WHERE c0.company_id = ? AND (c0.sales_rep_id IN ? OR (c0.sales_rep_id IS NULL AND c0.sales_released_at IS NULL AND c0.territory_id IN ?)))`,
		Vars: []interface{}{s.companyID, s.reps, s.terrs}}
}

// customer: syarat WHERE untuk tabel customers (a = nama / alias tabel).
func (s *salesScope) customer(a string) clause.Expr {
	return clause.Expr{SQL: "(" + a + ".id IN ? OR (" + a + ".sales_rep_id IS NULL AND (" + a + ".sales_released_at IS NOT NULL OR COALESCE(" + a + ".territory_id NOT IN ?, true)) AND (" +
		a + ".id IN (SELECT s1.customer_id FROM sales s1 WHERE s1.company_id = ? AND s1.deleted_at IS NULL AND s1.sales_rep_id IN ?) OR " +
		a + ".id IN (SELECT o1.customer_id FROM sales_orders o1 WHERE o1.company_id = ? AND o1.deleted_at IS NULL AND (o1.sales_rep_id IN ? OR o1.created_by IN ?)))))",
		Vars: []interface{}{s.owned(), s.terrsAll, s.companyID, s.reps, s.companyID, s.reps, s.users}}
}

// sale: syarat WHERE untuk tabel sales (faktur penjualan).
func (s *salesScope) sale(a string) clause.Expr {
	return clause.Expr{SQL: "(" + a + ".sales_rep_id IN ? OR (" + a + ".sales_rep_id IS NULL AND (" + a + ".customer_id IN ? OR " +
		a + ".sales_order_id IN (SELECT o1.id FROM sales_orders o1 WHERE o1.created_by IN ?))))",
		Vars: []interface{}{s.reps, s.owned(), s.users}}
}

// order: syarat WHERE untuk tabel sales_orders.
func (s *salesScope) order(a string) clause.Expr {
	return clause.Expr{SQL: "(" + a + ".sales_rep_id IN ? OR " + a + ".created_by IN ? OR (" + a + ".sales_rep_id IS NULL AND " + a + ".customer_id IN ?))",
		Vars: []interface{}{s.reps, s.users, s.owned()}}
}

// ret: syarat WHERE untuk tabel sales_returns.
func (s *salesScope) ret(a string) clause.Expr {
	return clause.Expr{SQL: "(" + a + ".sales_rep_id IN ? OR (" + a + ".sales_rep_id IS NULL AND (" + a + ".sale_id IN (SELECT s2.id FROM sales s2 WHERE ?) OR (" +
		a + ".sale_id IS NULL AND " + a + ".customer_id IN ?))))",
		Vars: []interface{}{s.reps, s.sale("s2"), s.owned()}}
}

// payDetail: baris pembayaran yang melunasi faktur / pesanan di batas ini (satu pembayaran bisa memuat faktur sales lain).
func (s *salesScope) payDetail(a string) clause.Expr {
	return clause.Expr{SQL: "(" + a + ".sale_id IN (SELECT s2.id FROM sales s2 WHERE ?) OR " + a + ".sales_order_id IN (SELECT o2.id FROM sales_orders o2 WHERE ?))",
		Vars: []interface{}{s.sale("s2"), s.order("o2")}}
}

// payment: syarat WHERE untuk tabel customer_payments.
func (s *salesScope) payment(a string) clause.Expr {
	return clause.Expr{SQL: "(EXISTS (SELECT 1 FROM customer_payment_details d2 WHERE d2.customer_payment_id = " + a + ".id AND d2.deleted_at IS NULL AND ?) OR (" +
		a + ".customer_id IN ? AND NOT EXISTS (SELECT 1 FROM customer_payment_details d3 WHERE d3.customer_payment_id = " + a + ".id AND d3.deleted_at IS NULL)))",
		Vars: []interface{}{s.payDetail("d2"), s.owned()}}
}

// visible: record ber-id ini ada di batas data. cond dibuat dengan alias x.
func (s *salesScope) visible(table string, id uuid.UUID, cond clause.Expr) bool {
	var n int64
	database.DB.Raw("SELECT COUNT(*) FROM "+table+" x WHERE x.id = ? AND ?", id, cond).Scan(&n)
	return n > 0
}

func (s *salesScope) seesCustomer(id uuid.UUID) bool {
	return s.visible("customers", id, s.customer("x"))
}
func (s *salesScope) seesSale(id uuid.UUID) bool   { return s.visible("sales", id, s.sale("x")) }
func (s *salesScope) seesOrder(id uuid.UUID) bool  { return s.visible("sales_orders", id, s.order("x")) }
func (s *salesScope) seesReturn(id uuid.UUID) bool { return s.visible("sales_returns", id, s.ret("x")) }

// denyCustomerScope: pelanggan di luar batas akun sales ditolak (true = sudah dijawab).
func denyCustomerScope(c *gin.Context, customerID uuid.UUID) bool {
	s := salesScopeOf(c)
	if s == nil || customerID == uuid.Nil || s.seesCustomer(customerID) {
		return false
	}
	utils.SendError(c, http.StatusForbidden, "Pelanggan ini bukan pelanggan Anda atau tim Anda. Minta Admin mengaturnya di Insentif Sales > Pelanggan Sales.", nil)
	return true
}

// salesOwnsDocument: dokumen milik pelanggan / transaksi di batas data akun sales.
func salesOwnsDocument(c *gin.Context, entityType string, entityID uuid.UUID) bool {
	s := salesScopeOf(c)
	if s == nil {
		return true
	}
	var table string
	var ok bool
	switch entityType {
	case "customer":
		table, ok = "customers", s.seesCustomer(entityID)
	case "sale":
		table, ok = "sales", s.seesSale(entityID)
	case "sales_order":
		table, ok = "sales_orders", s.seesOrder(entityID)
	case "sales_return":
		table, ok = "sales_returns", s.seesReturn(entityID)
	default: // dokumen pembelian dll. mengikuti hak Dokumen Pembelian
		return true
	}
	if !ok { // ID draf: dokumen diunggah dari form sebelum datanya disimpan
		var n int64
		database.DB.Raw("SELECT COUNT(*) FROM "+table+" WHERE id = ?", entityID).Scan(&n)
		ok = n == 0
	}
	if !ok {
		utils.SendError(c, http.StatusForbidden, "Dokumen ini bukan milik pelanggan / penjualan Anda atau tim Anda", nil)
	}
	return ok
}

// SalesDataGuard: membuka / mengubah satu record (route ber-:id) hanya bila ada di batas data akun sales.
func SalesDataGuard() gin.HandlerFunc {
	return func(c *gin.Context) {
		s := salesScopeOf(c)
		if s == nil {
			c.Next()
			return
		}
		path := strings.TrimPrefix(c.FullPath(), "/api/v1")
		deny := func(status int, msg string) {
			utils.SendError(c, status, msg, nil)
			c.Abort()
		}
		// Data gabungan seluruh unit yang tidak dipilah per sales
		for _, p := range []string{"/warehouse/returns", "/customer-points", "/reports/consolidated", "/reports/regulatory", "/reports/aging"} {
			if strings.HasPrefix(path, p) {
				deny(http.StatusForbidden, "Data ini memuat seluruh perusahaan dan tidak dibuka untuk akun sales")
				return
			}
		}
		// Retur jual dibuat & diproses Keuangan, Admin, atau Owner; akun sales hanya melihat.
		if strings.HasPrefix(path, "/sales/returns") && c.Request.Method != http.MethodGet {
			deny(http.StatusForbidden, "Retur penjualan hanya bisa dilakukan oleh Keuangan, Admin, atau Owner")
			return
		}
		i := strings.Index(path, "/:id")
		if i < 0 {
			c.Next()
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			c.Next()
			return
		}
		ok := true
		switch path[:i] {
		case "/customers":
			ok = s.seesCustomer(id)
		case "/sales", "/reports/invoices":
			ok = s.seesSale(id)
		case "/fulfillment":
			ok = s.seesSale(id)
			if !ok { // barang yang dititipkan Admin untuk diantar sales ini
				var n int64
				database.DB.Raw(`SELECT COUNT(*) FROM sales x JOIN sales_deliveries sd ON sd.company_id = x.company_id AND sd.delivery_no = x.delivery_order_no AND sd.deleted_at IS NULL
					WHERE x.id = ? AND sd.driver_id = ?`, id, s.userID).Scan(&n)
				ok = n > 0
			}
		case "/sales/orders", "/sales-app/orders":
			ok = s.seesOrder(id)
			if ok && c.Request.Method != http.MethodGet && !strings.HasSuffix(path, "/print") {
				var n int64
				database.DB.Raw("SELECT COUNT(*) FROM sales_orders WHERE id = ? AND created_by = ?", id, s.userID).Scan(&n)
				if n == 0 {
					deny(http.StatusForbidden, "Pesanan ini hanya bisa diubah oleh pembuatnya atau Admin. Anda hanya bisa melihat.")
					return
				}
			}
		case "/sales/returns":
			ok = s.seesReturn(id)
		case "/sales/payments", "/sales/bg-checks":
			ok = s.visible("customer_payments", id, s.payment("x"))
		}
		if !ok {
			deny(http.StatusNotFound, "Data tidak ditemukan atau bukan milik Anda / tim Anda")
			return
		}
		c.Next()
	}
}

// isSalesRoleNames: kumpulan peran ini termasuk akun sales yang dibatasi (aturan sama dengan salesScopeOf).
func isSalesRoleNames(roles []string) bool {
	sales := false
	for _, r := range roles {
		u := strings.ToUpper(strings.TrimSpace(r))
		if privilegedRoles[u] {
			return false
		}
		sales = sales || (strings.Contains(u, "SALES") && !strings.Contains(u, "ADMIN"))
	}
	return sales
}

// Notifikasi web untuk seluruh unit usaha disaring untuk akun sales: hanya nota / retur miliknya atau timnya.
func init() {
	services.SalesWebFilter = func(userID, companyID uuid.UUID, payload interface{}) bool {
		p, ok := payload.(map[string]string)
		if !ok {
			return false
		}
		id, err := uuid.Parse(p["sale_id"])
		if err != nil {
			return false
		}
		s := newSalesScope(companyID, userID, true)
		switch p["kind"] {
		case "":
			return s.seesSale(id)
		case "return":
			return s.seesReturn(id)
		}
		return false // pesanan baru, pembelian, dan data pelanggan: hanya untuk Admin
	}
}
