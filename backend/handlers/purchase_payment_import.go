package handlers

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"io"
	"math"
	"net/http"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ==========================================
// IMPORT PEMBAYARAN HUTANG DARI EXCEL / CSV
// ==========================================
// File dibaca & dicocokkan di sini (tidak ada data yang disimpan).
// Penyimpanan dilakukan frontend lewat POST /purchases/payments per supplier,
// sehingga seluruh validasi & jurnal pembayaran hutang tetap sama.

const maxPaymentImportSize = 5 << 20 // 5 MB

type paymentImportRow struct {
	RowNo         int        `json:"row_no"`
	InvoiceNo     string     `json:"invoice_no"`
	AmountPaid    float64    `json:"amount_paid"`
	Discount      float64    `json:"discount"`
	Notes         string     `json:"notes"`
	Valid         bool       `json:"valid"`
	Error         string     `json:"error,omitempty"`
	PurchaseID    *uuid.UUID `json:"purchase_id,omitempty"`
	PurchaseNo    string     `json:"purchase_no,omitempty"`
	PbfInvoiceNo  string     `json:"pbf_invoice_no,omitempty"`
	PurchaseDate  *time.Time `json:"purchase_date,omitempty"`
	SupplierID    *uuid.UUID `json:"supplier_id,omitempty"`
	SupplierName  string     `json:"supplier_name,omitempty"`
	Remaining     float64    `json:"remaining"`
	RemainingLeft float64    `json:"remaining_after"`
}

// ParseSupplierPaymentImport: POST /purchases/payments/import/parse (multipart, field "file")
func (h *PurchaseHandler) ParseSupplierPaymentImport(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)

	fh, err := c.FormFile("file")
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Pilih file Excel (.xlsx) atau CSV terlebih dahulu", nil)
		return
	}
	if fh.Size > maxPaymentImportSize {
		utils.SendError(c, http.StatusBadRequest, "Ukuran file maksimal 5 MB", nil)
		return
	}
	f, err := fh.Open()
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "File tidak dapat dibuka", err.Error())
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxPaymentImportSize+1))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "File tidak dapat dibaca", err.Error())
		return
	}

	var grid [][]string
	switch strings.ToLower(filepath.Ext(fh.Filename)) {
	case ".xlsx":
		grid, err = readXlsxGrid(data)
	case ".csv", ".txt":
		grid, err = readCsvGrid(data)
	case ".xls":
		err = fmt.Errorf("format .xls (Excel 97-2003) belum didukung. Buka file di Excel lalu Simpan Sebagai .xlsx atau .csv")
	default:
		err = fmt.Errorf("format file tidak didukung, gunakan .xlsx atau .csv")
	}
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}

	rows, err := extractPaymentImportRows(grid)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if len(rows) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Tidak ada baris dengan Jumlah Bayar / Potongan yang diisi", nil)
		return
	}

	matchPaymentImportRows(companyID, rows)

	valid := 0
	var totalPaid, totalDisc float64
	suppliers := map[uuid.UUID]bool{}
	for _, r := range rows {
		if r.Valid {
			valid++
			totalPaid += r.AmountPaid
			totalDisc += r.Discount
			suppliers[*r.SupplierID] = true
		}
	}
	utils.SendSuccess(c, fmt.Sprintf("%d dari %d baris siap diproses", valid, len(rows)), gin.H{
		"rows":           rows,
		"valid_count":    valid,
		"invalid_count":  len(rows) - valid,
		"supplier_count": len(suppliers),
		"total_paid":     totalPaid,
		"total_discount": totalDisc,
	})
}

// ---------- pencocokan dengan faktur hutang ----------

func matchPaymentImportRows(companyID uuid.UUID, rows []*paymentImportRow) {
	used := map[uuid.UUID]float64{} // total bayar+potongan per faktur dari baris sebelumnya di file yang sama
	for _, r := range rows {
		if r.Error != "" {
			continue
		}
		var cands []models.Purchase
		database.DB.Preload("Supplier").
			Where("company_id = ? AND status <> 'CANCELLED'", companyID).
			Where("(LOWER(TRIM(invoice_no)) = LOWER(?) OR LOWER(TRIM(pbf_invoice_no)) = LOWER(?))", r.InvoiceNo, r.InvoiceNo).
			Find(&cands)
		if len(cands) == 0 {
			r.Error = "No faktur tidak ditemukan"
			continue
		}
		// Utamakan kecocokan nomor faktur internal
		sort.SliceStable(cands, func(i, j int) bool {
			return strings.EqualFold(strings.TrimSpace(cands[i].InvoiceNo), r.InvoiceNo) &&
				!strings.EqualFold(strings.TrimSpace(cands[j].InvoiceNo), r.InvoiceNo)
		})
		if len(cands) > 1 && !strings.EqualFold(strings.TrimSpace(cands[0].InvoiceNo), r.InvoiceNo) {
			r.Error = "No faktur supplier cocok dengan lebih dari satu faktur, gunakan No Faktur internal"
			continue
		}
		p := cands[0]
		pid, sid := p.ID, p.SupplierID
		pdate := p.Date
		r.PurchaseID = &pid
		r.PurchaseNo = p.InvoiceNo
		r.PbfInvoiceNo = p.PBFInvoiceNo
		r.PurchaseDate = &pdate
		r.SupplierID = &sid
		if p.Supplier != nil {
			r.SupplierName = p.Supplier.Name
		}
		r.Remaining = p.RemainingAmount

		verified := p.IsVerified || p.VerificationStatus == "APPROVED" || p.VerificationStatus == "SELESAI"
		switch {
		case !verified:
			r.Error = "Faktur belum diverifikasi / disetujui, belum menjadi hutang"
		case p.RemainingAmount <= 0.01:
			r.Error = "Faktur sudah lunas"
		default:
			need := r.AmountPaid + r.Discount + used[pid]
			if need > p.RemainingAmount+0.01 {
				r.Error = fmt.Sprintf("Bayar + potongan (%s) melebihi sisa hutang %s", formatRupiah(r.AmountPaid+r.Discount), formatRupiah(p.RemainingAmount-used[pid]))
			} else {
				used[pid] += r.AmountPaid + r.Discount
				r.RemainingLeft = p.RemainingAmount - used[pid]
				r.Valid = true
			}
		}
	}
}

// ---------- pembacaan baris ----------

var importHeaderAliases = map[string][]string{
	"invoice":  {"no faktur", "nomor faktur", "no. faktur", "no transaksi", "no. transaksi", "invoice", "invoice no", "no invoice"},
	"amount":   {"jumlah bayar", "bayar", "nilai bayar", "nominal bayar", "jumlah pembayaran", "amount"},
	"discount": {"potongan", "diskon", "discount", "keringanan"},
	"notes":    {"keterangan", "catatan", "notes"},
}

func normHeader(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimSuffix(s, ":")
	s = strings.Join(strings.Fields(s), " ")
	return s
}

func extractPaymentImportRows(grid [][]string) ([]*paymentImportRow, error) {
	headerRow, cols := -1, map[string]int{}
	for i := 0; i < len(grid) && i < 15 && headerRow < 0; i++ {
		found := map[string]int{}
		for j, cell := range grid[i] {
			h := normHeader(cell)
			for key, aliases := range importHeaderAliases {
				if _, ok := found[key]; ok {
					continue
				}
				for _, a := range aliases {
					if h == a {
						found[key] = j
						break
					}
				}
			}
		}
		if _, ok := found["invoice"]; ok {
			if _, ok2 := found["amount"]; ok2 {
				headerRow, cols = i, found
			}
		}
	}
	if headerRow < 0 {
		return nil, fmt.Errorf("kolom \"No Faktur\" dan \"Jumlah Bayar\" tidak ditemukan. Gunakan template dari tombol Download Template")
	}

	get := func(row []string, key string) string {
		idx, ok := cols[key]
		if !ok || idx >= len(row) {
			return ""
		}
		return strings.TrimSpace(row[idx])
	}

	var out []*paymentImportRow
	for i := headerRow + 1; i < len(grid); i++ {
		row := grid[i]
		inv := get(row, "invoice")
		amtStr, discStr := get(row, "amount"), get(row, "discount")
		if inv == "" && amtStr == "" && discStr == "" {
			continue
		}
		if strings.EqualFold(inv, "total") {
			continue
		}
		r := &paymentImportRow{RowNo: i + 1, InvoiceNo: inv, Notes: get(row, "notes")}
		amt, errA := parseImportAmount(amtStr)
		disc, errD := parseImportAmount(discStr)
		switch {
		case errA != nil:
			r.Error = "Jumlah bayar bukan angka: " + amtStr
		case errD != nil:
			r.Error = "Potongan bukan angka: " + discStr
		case amt < 0 || disc < 0:
			r.Error = "Jumlah bayar / potongan tidak boleh minus"
		case amt == 0 && disc == 0:
			continue // baris template yang tidak diisi
		case inv == "":
			r.Error = "No faktur kosong"
		}
		r.AmountPaid = math.Round(amt*100) / 100
		r.Discount = math.Round(disc*100) / 100
		out = append(out, r)
	}
	return out, nil
}

var idThousandsRe = regexp.MustCompile(`^\d{1,3}(\.\d{3})+(,\d+)?$`)
var enThousandsRe = regexp.MustCompile(`^\d{1,3}(,\d{3})+(\.\d+)?$`)

// parseImportAmount menerima 1500000, 1.500.000, 1.500.000,50, 1,500,000.50, "Rp 1.500.000"
func parseImportAmount(s string) (float64, error) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(strings.TrimPrefix(s, "Rp."), "Rp")
	s = strings.ReplaceAll(strings.TrimSpace(s), " ", "")
	if s == "" || s == "-" {
		return 0, nil
	}
	switch {
	case idThousandsRe.MatchString(s):
		s = strings.ReplaceAll(s, ".", "")
		s = strings.Replace(s, ",", ".", 1)
	case enThousandsRe.MatchString(s):
		s = strings.ReplaceAll(s, ",", "")
	case strings.Count(s, ",") == 1 && !strings.Contains(s, "."):
		s = strings.Replace(s, ",", ".", 1)
	}
	return strconv.ParseFloat(s, 64)
}

func readCsvGrid(data []byte) ([][]string, error) {
	data = bytes.TrimPrefix(data, []byte{0xEF, 0xBB, 0xBF})
	firstLine := string(data)
	if i := strings.IndexAny(firstLine, "\r\n"); i >= 0 {
		firstLine = firstLine[:i]
	}
	r := csv.NewReader(bytes.NewReader(data))
	if strings.Count(firstLine, ";") > strings.Count(firstLine, ",") {
		r.Comma = ';'
	}
	r.FieldsPerRecord = -1
	r.LazyQuotes = true
	grid, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("file CSV tidak valid: %v", err)
	}
	return grid, nil
}

// readXlsxGrid membaca sheet pertama file .xlsx (shared strings, inline string, angka).
func readXlsxGrid(data []byte) ([][]string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("file .xlsx tidak valid atau rusak")
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[strings.TrimPrefix(f.Name, "/")] = f
	}
	readFile := func(name string) ([]byte, error) {
		f, ok := files[name]
		if !ok {
			return nil, fmt.Errorf("bagian %s tidak ditemukan", name)
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(io.LimitReader(rc, 50<<20))
	}

	// Sheet pertama sesuai urutan workbook
	sheetPath := ""
	if wb, err := readFile("xl/workbook.xml"); err == nil {
		var w struct {
			Sheets []struct {
				RID string `xml:"http://schemas.openxmlformats.org/officeDocument/2006/relationships id,attr"`
			} `xml:"sheets>sheet"`
		}
		if xml.Unmarshal(wb, &w) == nil && len(w.Sheets) > 0 {
			if rels, err := readFile("xl/_rels/workbook.xml.rels"); err == nil {
				var rr struct {
					Rels []struct {
						ID     string `xml:"Id,attr"`
						Target string `xml:"Target,attr"`
					} `xml:"Relationship"`
				}
				if xml.Unmarshal(rels, &rr) == nil {
					for _, rel := range rr.Rels {
						if rel.ID == w.Sheets[0].RID {
							t := strings.TrimPrefix(rel.Target, "/")
							if !strings.HasPrefix(t, "xl/") {
								t = "xl/" + t
							}
							sheetPath = t
						}
					}
				}
			}
		}
	}
	if _, ok := files[sheetPath]; !ok {
		sheetPath = "xl/worksheets/sheet1.xml"
	}
	sheetData, err := readFile(sheetPath)
	if err != nil {
		return nil, fmt.Errorf("sheet pertama tidak ditemukan di file .xlsx")
	}

	var shared []string
	if ss, err := readFile("xl/sharedStrings.xml"); err == nil {
		var sst struct {
			SI []struct {
				T string `xml:"t"`
				R []struct {
					T string `xml:"t"`
				} `xml:"r"`
			} `xml:"si"`
		}
		if xml.Unmarshal(ss, &sst) == nil {
			for _, si := range sst.SI {
				if len(si.R) > 0 {
					var b strings.Builder
					for _, r := range si.R {
						b.WriteString(r.T)
					}
					shared = append(shared, b.String())
				} else {
					shared = append(shared, si.T)
				}
			}
		}
	}

	var ws struct {
		Rows []struct {
			R     int `xml:"r,attr"`
			Cells []struct {
				Ref string `xml:"r,attr"`
				T   string `xml:"t,attr"`
				V   string `xml:"v"`
				IS  struct {
					T string `xml:"t"`
					R []struct {
						T string `xml:"t"`
					} `xml:"r"`
				} `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal(sheetData, &ws); err != nil {
		return nil, fmt.Errorf("isi sheet tidak dapat dibaca")
	}

	maxRow := 0
	for i, r := range ws.Rows {
		if r.R == 0 {
			ws.Rows[i].R = i + 1
		}
		if ws.Rows[i].R > maxRow {
			maxRow = ws.Rows[i].R
		}
	}
	if maxRow > 20000 {
		return nil, fmt.Errorf("file terlalu besar (maksimal 20.000 baris)")
	}
	grid := make([][]string, maxRow)
	for _, r := range ws.Rows {
		row := []string{}
		for ci, cell := range r.Cells {
			col := ci
			if cell.Ref != "" {
				col = xlsxColIndex(cell.Ref)
			}
			val := cell.V
			switch cell.T {
			case "s":
				if idx, err := strconv.Atoi(strings.TrimSpace(cell.V)); err == nil && idx >= 0 && idx < len(shared) {
					val = shared[idx]
				}
			case "inlineStr":
				if len(cell.IS.R) > 0 {
					var b strings.Builder
					for _, x := range cell.IS.R {
						b.WriteString(x.T)
					}
					val = b.String()
				} else {
					val = cell.IS.T
				}
			}
			for len(row) <= col {
				row = append(row, "")
			}
			row[col] = val
		}
		grid[r.R-1] = row
	}
	return grid, nil
}

// xlsxColIndex: "C12" -> 2
func xlsxColIndex(ref string) int {
	n := 0
	for _, ch := range ref {
		if ch >= 'A' && ch <= 'Z' {
			n = n*26 + int(ch-'A'+1)
		} else if ch >= 'a' && ch <= 'z' {
			n = n*26 + int(ch-'a'+1)
		} else {
			break
		}
	}
	if n == 0 {
		return 0
	}
	return n - 1
}
