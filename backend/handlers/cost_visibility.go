package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// ---------- Penyaringan field sensitif pada respons GET ----------
//
// Beberapa endpoint (daftar item, pelanggan, pemasok, akun, dasbor) dipakai sebagai data pilihan
// oleh banyak layar, jadi tidak bisa dikunci per modul. Sebagai gantinya, field sensitifnya
// dikosongkan (teks "" / angka 0 / daftar []) untuk peran yang tidak berhak. Kuncinya tetap ada
// supaya layar tidak error.

type costBufWriter struct {
	gin.ResponseWriter
	buf    bytes.Buffer
	status int
	wrote  bool
}

func (w *costBufWriter) WriteHeader(code int)              { w.status = code; w.wrote = true }
func (w *costBufWriter) WriteHeaderNow()                   {}
func (w *costBufWriter) Status() int                       { return w.status }
func (w *costBufWriter) Size() int                         { return w.buf.Len() }
func (w *costBufWriter) Written() bool                     { return w.wrote || w.buf.Len() > 0 }
func (w *costBufWriter) Write(b []byte) (int, error)       { return w.buf.Write(b) }
func (w *costBufWriter) WriteString(s string) (int, error) { return w.buf.WriteString(s) }

// maskGET membungkus rute GET. pick mengembalikan fungsi penyaring untuk pemanggil ini,
// atau nil bila pemanggil berhak melihat semuanya.
func maskGET(pick func(c *gin.Context) func(v interface{})) gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method != http.MethodGet {
			c.Next()
			return
		}
		filter := pick(c)
		if filter == nil {
			c.Next()
			return
		}
		orig := c.Writer
		bw := &costBufWriter{ResponseWriter: orig, status: http.StatusOK}
		c.Writer = bw
		c.Next()
		c.Writer = orig

		body := bw.buf.Bytes()
		if strings.Contains(orig.Header().Get("Content-Type"), "json") && len(body) > 0 {
			dec := json.NewDecoder(bytes.NewReader(body))
			dec.UseNumber()
			var v interface{}
			if dec.Decode(&v) == nil {
				filter(v)
				if out, err := json.Marshal(v); err == nil {
					body = out
				}
			}
		}
		orig.Header().Set("Content-Length", strconv.Itoa(len(body)))
		orig.WriteHeader(bw.status)
		_, _ = orig.Write(body)
	}
}

// blank mengosongkan nilai: teks "", angka 0, daftar [], objek dikosongkan isinya.
func blank(v interface{}) interface{} {
	switch t := v.(type) {
	case string:
		return ""
	case json.Number:
		return json.Number("0")
	case []interface{}:
		return []interface{}{}
	case map[string]interface{}:
		for k, child := range t {
			t[k] = blank(child)
		}
		return t
	default:
		return v
	}
}

// blankKeys mengosongkan semua kunci bernama di mana pun dalam dokumen JSON.
func blankKeys(v interface{}, keys map[string]bool) {
	switch t := v.(type) {
	case map[string]interface{}:
		for k, child := range t {
			if keys[k] {
				t[k] = blank(child)
				continue
			}
			blankKeys(child, keys)
		}
	case []interface{}:
		for _, child := range t {
			blankKeys(child, keys)
		}
	}
}

func keySet(keys ...string) map[string]bool {
	s := make(map[string]bool, len(keys))
	for _, k := range keys {
		s[k] = true
	}
	return s
}

// canAccess: admin sistem, atau punya hak "open" pada salah satu modul openMods,
// atau hak "edit" pada salah satu modul editMods.
func canAccess(c *gin.Context, openMods, editMods []string) bool {
	if isSystemAdmin(c) {
		return true
	}
	mods := permsForRoles(ctxRoles(c))
	return (len(openMods) > 0 && allowed(mods, openMods, "open")) || (len(editMods) > 0 && allowed(mods, editMods, "edit"))
}

// ---------- Harga beli / HPP ----------

var (
	costOpenMods = m("History Harga Beli", "Tampil Harga Pokok pada Pencarian Item Pembelian",
		"Tampil Harga Pokok pada Item Masuk", "Koreksi Nilai Persediaan", "Jurnal", "Perkiraan",
		"Laporan Laba Jual", "Laporan Analisa Laba Jual", "Laporan Persediaan (Excel)")
	costEditMods = m("Pembelian", "Pesanan Pembelian", "Bayar Hutang", "Retur Beli", "Daftar Item", "Item Baru")
	costFields   = keySet("purchase_price", "avg_cost", "last_purchase_price", "cost_price", "total_value", "stock_value")
)

// canViewCost: boleh melihat harga beli / HPP.
func canViewCost(c *gin.Context) bool { return canAccess(c, costOpenMods, costEditMods) }

// HideCostFields: GET /products, /products/:id, /inventory/balances.
func HideCostFields() gin.HandlerFunc {
	return maskGET(func(c *gin.Context) func(interface{}) {
		if canViewCost(c) {
			return nil
		}
		return func(v interface{}) { blankKeys(v, costFields) }
	})
}

// ---------- Data pribadi / keuangan pelanggan dan pemasok ----------

var (
	customerOpenMods = m("Pelanggan", "Pesanan Penjualan", "Penjualan", "Kasir", "Bayar Piutang", "Retur Jual", "Faktur Pajak Keluaran")
	customerFields   = keySet("nik", "npwp", "tax_address", "apj_phone", "credit_limit", "credit_balance")
	supplierOpenMods = m("Supplier", "Bayar Hutang", "Faktur Pajak Masukan", "Deposit Supplier")
	supplierEditMods = m("Pembelian", "Pesanan Pembelian")
	supplierFields   = keySet("bank_name", "bank_account", "bank_holder", "npwp")
)

// HideCustomerSensitive: GET /customers, /customers/:id.
func HideCustomerSensitive() gin.HandlerFunc {
	return maskGET(func(c *gin.Context) func(interface{}) {
		if canAccess(c, customerOpenMods, nil) {
			return nil
		}
		return func(v interface{}) { blankKeys(v, customerFields) }
	})
}

// HideSupplierSensitive: GET /suppliers, /suppliers/:id.
func HideSupplierSensitive() gin.HandlerFunc {
	return maskGET(func(c *gin.Context) func(interface{}) {
		if canAccess(c, supplierOpenMods, supplierEditMods) {
			return nil
		}
		return func(v interface{}) { blankKeys(v, supplierFields) }
	})
}

// ---------- Akun (COA), pengguna, dasbor ----------

var (
	accountingOpenMods = m("Perkiraan", "Jurnal", "Kas Masuk", "Kas Keluar", "Kas Transfer", "Buku Besar",
		"Deposit Pelanggan", "Deposit Supplier", "Laporan Neraca", "Laporan Neraca Saldo", "Laporan Laba/Rugi", "Laporan Daftar Jurnal")
	userAdminMods = m("User Manajemen")
	userFields    = keySet("email", "phone", "last_login_at", "totp_enabled", "totp_enabled_at")
)

// HideAccountBalances: GET /accounting/accounts. Nama akun tetap tampil (dipakai sebagai pilihan).
func HideAccountBalances() gin.HandlerFunc {
	return maskGET(func(c *gin.Context) func(interface{}) {
		if canAccess(c, accountingOpenMods, nil) {
			return nil
		}
		return func(v interface{}) { blankKeys(v, keySet("balance", "opening_balance")) }
	})
}

// HideUserContacts: GET /users. Peran tanpa modul User Manajemen hanya melihat nama dan peran.
func HideUserContacts() gin.HandlerFunc {
	return maskGET(func(c *gin.Context) func(interface{}) {
		if canAccess(c, userAdminMods, nil) {
			return nil
		}
		return func(v interface{}) { blankKeys(v, userFields) }
	})
}

// FilterDashboard: GET /dashboard/summary. Bagian keuangan, hutang, dan piutang dikosongkan
// untuk peran yang tidak mengurusnya.
func FilterDashboard() gin.HandlerFunc {
	return maskGET(func(c *gin.Context) func(interface{}) {
		if isSystemAdmin(c) {
			return nil
		}
		fin := canAccess(c, accountingOpenMods, nil)
		recv := fin || canAccess(c, m("Bayar Piutang"), nil)
		pay := fin || canAccess(c, m("Bayar Hutang"), m("Pembelian", "Pesanan Pembelian"))
		if fin && recv && pay {
			return nil
		}
		return func(v interface{}) {
			root, ok := v.(map[string]interface{})
			if !ok {
				return
			}
			if data, ok := root["data"].(map[string]interface{}); ok {
				root = data
			}
			hide := func(key string) {
				if val, ok := root[key]; ok {
					root[key] = blank(val)
				}
			}
			if !fin {
				hide("financials")
			}
			if !recv {
				hide("due_receivables")
			}
			if !pay {
				hide("due_payables")
				hide("purchase_summary")
			}
		}
	})
}
