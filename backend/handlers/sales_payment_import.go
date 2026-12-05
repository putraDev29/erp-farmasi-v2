package handlers

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// ==========================================
// IMPORT PEMBAYARAN PIUTANG DARI EXCEL / CSV
// ==========================================
// Hanya membaca & mencocokkan. Penyimpanan lewat POST /sales/payments per pelanggan
// (validasi, jurnal & kas sama persis dengan input manual).

type receivableImportRow struct {
	RowNo          int        `json:"row_no"`
	InvoiceNo      string     `json:"invoice_no"`
	AmountPaid     float64    `json:"amount_paid"`
	Discount       float64    `json:"discount"`
	Notes          string     `json:"notes"`
	Valid          bool       `json:"valid"`
	Error          string     `json:"error,omitempty"`
	SaleID         *uuid.UUID `json:"sale_id,omitempty"`
	SaleNo         string     `json:"sale_no,omitempty"`
	SaleDate       *time.Time `json:"sale_date,omitempty"`
	CustomerID     *uuid.UUID `json:"customer_id,omitempty"`
	CustomerName   string     `json:"customer_name,omitempty"`
	Remaining      float64    `json:"remaining"`
	RemainingAfter float64    `json:"remaining_after"`
}

// ParseCustomerPaymentImport: POST /sales/payments/import/parse (multipart, field "file")
func (h *SalesHandler) ParseCustomerPaymentImport(c *gin.Context) {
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

	base, err := extractPaymentImportRows(grid)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}
	if len(base) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Tidak ada baris dengan Jumlah Bayar / Potongan yang diisi", nil)
		return
	}

	rows := make([]*receivableImportRow, 0, len(base))
	for _, b := range base {
		rows = append(rows, &receivableImportRow{
			RowNo: b.RowNo, InvoiceNo: b.InvoiceNo, AmountPaid: b.AmountPaid, Discount: b.Discount, Notes: b.Notes, Error: b.Error,
		})
	}

	used := map[uuid.UUID]float64{}
	for _, r := range rows {
		if r.Error != "" {
			continue
		}
		var cands []models.Sale
		database.DB.Preload("Customer").
			Where("company_id = ? AND status <> 'CANCELLED'", companyID).
			Where("LOWER(TRIM(invoice_no)) = LOWER(?)", r.InvoiceNo).
			Find(&cands)
		if len(cands) == 0 {
			r.Error = "No faktur tidak ditemukan"
			continue
		}
		sort.SliceStable(cands, func(i, j int) bool { return cands[i].Date.After(cands[j].Date) })
		s := cands[0]
		sid, cid, sdate := s.ID, s.CustomerID, s.Date
		r.SaleID, r.SaleNo, r.SaleDate, r.CustomerID = &sid, s.InvoiceNo, &sdate, &cid
		if s.Customer != nil {
			r.CustomerName = s.Customer.Name
		}
		r.Remaining = s.RemainingAmount
		switch {
		case s.RemainingAmount <= 0.01:
			r.Error = "Faktur sudah lunas"
		case r.AmountPaid+r.Discount+used[sid] > s.RemainingAmount+0.01:
			r.Error = fmt.Sprintf("Bayar + potongan (%s) melebihi sisa piutang %s", formatRupiah(r.AmountPaid+r.Discount), formatRupiah(s.RemainingAmount-used[sid]))
		default:
			used[sid] += r.AmountPaid + r.Discount
			r.RemainingAfter = s.RemainingAmount - used[sid]
			r.Valid = true
		}
	}

	valid := 0
	var totalPaid, totalDisc float64
	customers := map[uuid.UUID]bool{}
	for _, r := range rows {
		if r.Valid {
			valid++
			totalPaid += r.AmountPaid
			totalDisc += r.Discount
			customers[*r.CustomerID] = true
		}
	}
	utils.SendSuccess(c, fmt.Sprintf("%d dari %d baris siap diproses", valid, len(rows)), gin.H{
		"rows":           rows,
		"valid_count":    valid,
		"invalid_count":  len(rows) - valid,
		"customer_count": len(customers),
		"total_paid":     totalPaid,
		"total_discount": totalDisc,
	})
}
