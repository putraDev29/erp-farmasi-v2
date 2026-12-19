package middleware

import (
	"log"
	"net/http"
	"strings"
	"sync"

	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

// CompanyGuard: pengaman pemisahan data antar unit usaha (PBF / Apotek).
//
// Setiap route ber-parameter :id dipetakan ke tabelnya. Bila record ditemukan tetapi milik
// unit usaha lain (company_id berbeda dari unit aktif di token), request ditolak 404,
// sehingga data PBF tidak bisa dibuka / diubah / dihapus dari Apotek dan sebaliknya.
var guardedTables = map[string]string{
	"/accounting/accounts":          "accounts",
	"/accounting/assets/groups":     "asset_groups",
	"/accounting/assets/depreciate/runs": "asset_depreciation_runs",
	"/accounting/audit-notes":       "audit_notes",
	"/accounting/cash-transactions": "cash_transactions",
	"/accounting/deposits":          "deposit_records",
	"/accounting/fixed-assets":      "fixed_assets",
	"/accounting/initial-balances":  "initial_balance_entries",
	"/assembly/finished":            "assembly_finisheds",
	"/assembly/orders":              "assembly_orders",
	"/assembly/processes":           "assembly_processes",
	"/banks":                        "banks",
	"/brands":                       "brands",
	"/categories":                   "categories",
	"/customer-groups":              "customer_groups",
	"/customers":                    "customers",
	"/prescriptions":                "prescriptions",
	"/cashier-shifts":               "cashier_shifts",
	"/inventory/temperature-logs":   "temperature_logs",
	"/inventory/destructions":       "drug_destructions",
	"/discounts/periodic":           "periodic_discounts",
	"/periodic-discounts":           "periodic_discounts",
	"/e-moneys":                     "e_moneys",
	"/inventory/initial-stock":      "initial_stock_entries",
	"/inventory/item-entries":       "item_entries",
	"/inventory/item-exits":         "item_exits",
	"/inventory/transfer-orders":    "item_transfer_orders",
	"/inventory/transfers":          "warehouse_transfers",
	"/periodic-promotions":          "periodic_promotions",
	"/promotions/periodic":          "periodic_promotions",
	"/promotions/tebus-murah":       "tebus_murah_promotions",
	"/tebus-murah-promotions":       "tebus_murah_promotions",
	"/products":                     "products",
	"/purchases":                    "purchases",
	"/purchases/orders":             "purchase_orders",
	"/purchases/payments":           "supplier_payments",
	"/purchases/returns":            "purchase_returns",
	"/reports/invoices":             "sales",
	"/sales":                        "sales",
	"/sales-reps":                   "sales_representatives",
	"/sales/commissions":            "sales_commission_payments",
	"/sales/deliveries":             "sales_deliveries",
	"/sales/orders":                 "sales_orders",
	"/sales/payments":               "customer_payments",
	"/sales/returns":                "sales_returns",
	"/settings/numbering":           "numbering_formats",
	"/shipping-fees":                "shipping_fees",
	"/sp-types":                     "sp_types",
	"/sub-categories":               "sub_categories",
	"/sub-territories":              "sub_territories",
	"/suppliers":                    "suppliers",
	"/territories":                  "territories",
	"/units":                        "units",
	"/variants":                     "variants",
	"/users":                        "users",
}

var (
	guardOnce   sync.Once
	guardActive map[string]bool // tabel yang benar-benar punya kolom company_id
)

func loadGuardTables(db *gorm.DB) {
	guardActive = map[string]bool{}
	var tables []string
	db.Raw("SELECT table_name FROM information_schema.columns WHERE table_schema = 'public' AND column_name = 'company_id'").Scan(&tables)
	has := map[string]bool{}
	for _, t := range tables {
		has[t] = true
	}
	for _, t := range guardedTables {
		if has[t] {
			guardActive[t] = true
		} else {
			log.Printf("[CompanyGuard] tabel %s tidak memiliki company_id, dilewati", t)
		}
	}
}

// guardTableFor: tabel untuk pola route, mis. "/api/v1/sales/orders/:id/approve" -> sales_orders.
func guardTableFor(fullPath string) string {
	i := strings.Index(fullPath, "/:id")
	if i < 0 {
		return ""
	}
	prefix := strings.TrimPrefix(fullPath[:i], "/api/v1")
	return guardedTables[prefix]
}

func CompanyGuard(db *gorm.DB) gin.HandlerFunc {
	return func(c *gin.Context) {
		table := guardTableFor(c.FullPath())
		if table == "" {
			c.Next()
			return
		}
		guardOnce.Do(func() { loadGuardTables(db) })
		if !guardActive[table] {
			c.Next()
			return
		}
		id, err := uuid.Parse(c.Param("id"))
		if err != nil {
			c.Next()
			return
		}
		companyID, ok := c.Get("company_id")
		if !ok {
			c.Next()
			return
		}
		var owner []string
		db.Raw("SELECT company_id::text FROM "+table+" WHERE id = ?", id).Scan(&owner)
		if len(owner) > 0 && owner[0] != companyID.(uuid.UUID).String() {
			// Owner boleh mengelola user di unit mana pun
			if table == "users" && isOwnerUser(db, c) {
				c.Next()
				return
			}
			utils.SendError(c, http.StatusNotFound, "Data tidak ditemukan di unit usaha aktif", nil)
			c.Abort()
			return
		}
		c.Next()
	}
}

func isOwnerUser(db *gorm.DB, c *gin.Context) bool {
	uid, ok := c.Get("user_id")
	if !ok {
		return false
	}
	var owner []bool
	db.Raw("SELECT is_owner FROM users WHERE id = ?", uid).Scan(&owner)
	return len(owner) > 0 && owner[0]
}
