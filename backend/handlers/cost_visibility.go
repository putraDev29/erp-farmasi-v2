package handlers

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

// Harga beli / HPP hanya untuk peran yang memang mengurus pembelian, persediaan bernilai,
// akuntansi, atau mengelola data item. Peran lain (Sales, Kasir, Gudang, ...) tidak melihatnya.
var costViewModules = m(
	"Pembelian", "Pesanan Pembelian", "Bayar Hutang", "Retur Beli", "History Harga Beli",
	"Tampil Harga Pokok pada Pencarian Item Pembelian", "Tampil Harga Pokok pada Item Masuk",
	"Koreksi Nilai Persediaan", "Jurnal", "Perkiraan", "Laporan Laba Jual", "Laporan Analisa Laba Jual",
	"Laporan Persediaan (Excel)",
)

var costEditModules = m("Daftar Item", "Item Baru")

// canViewCost: boleh melihat harga beli / HPP.
func canViewCost(c *gin.Context) bool {
	if isSystemAdmin(c) {
		return true
	}
	mods := permsForRoles(ctxRoles(c))
	return allowed(mods, costViewModules, "open") || allowed(mods, costEditModules, "edit")
}

// Nama field biaya yang disembunyikan dari peran tanpa hak lihat harga beli.
var costFields = map[string]bool{
	"purchase_price": true, "avg_cost": true, "last_purchase_price": true,
	"cost_price": true, "total_value": true, "stock_value": true,
}

func stripCostFields(v interface{}) {
	switch t := v.(type) {
	case map[string]interface{}:
		for k, child := range t {
			if costFields[k] {
				t[k] = json.Number("0")
				continue
			}
			stripCostFields(child)
		}
	case []interface{}:
		for _, child := range t {
			stripCostFields(child)
		}
	}
}

type costBufWriter struct {
	gin.ResponseWriter
	buf    bytes.Buffer
	status int
	wrote  bool
}

func (w *costBufWriter) WriteHeader(code int) { w.status = code; w.wrote = true }
func (w *costBufWriter) WriteHeaderNow()              {}
func (w *costBufWriter) Status() int                  { return w.status }
func (w *costBufWriter) Size() int                    { return w.buf.Len() }
func (w *costBufWriter) Written() bool { return w.wrote || w.buf.Len() > 0 }
func (w *costBufWriter) Write(b []byte) (int, error)  { return w.buf.Write(b) }
func (w *costBufWriter) WriteString(s string) (int, error) { return w.buf.WriteString(s) }

// HideCostFields: untuk rute baca data item/stok. Peran tanpa hak lihat harga beli menerima
// field harga beli / HPP bernilai 0 (kunci tetap ada supaya layar tidak error).
func HideCostFields() gin.HandlerFunc {
	return func(c *gin.Context) {
		if c.Request.Method != http.MethodGet || canViewCost(c) {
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
				stripCostFields(v)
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
