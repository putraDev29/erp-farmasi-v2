package handlers

import (
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"regexp"
	"strings"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Impor barcode pabrik ke master produk.
//
// Setiap obat punya satu baris untuk satuan dasar (disimpan di products.barcode) dan satu baris
// per satuan besar (Strip/Box, disimpan di unit_conversions.barcode). Barcode inilah yang di-scan
// picker & checker di HP ("scan barcode obat"), sebelum scan barcode ED.

type barcodeSheetRow struct {
	ProductID    uuid.UUID  `json:"product_id"`
	ConversionID *uuid.UUID `json:"conversion_id,omitempty"`
	Code         string     `json:"code"`
	Name         string     `json:"name"`
	Unit         string     `json:"unit"`
	Multiplier   float64    `json:"multiplier"`
	Barcode      string     `json:"barcode"`
}

// GET /products/barcode-sheet — daftar obat × satuan beserta barcode saat ini (untuk template Excel).
func (h *MasterHandler) GetProductBarcodeSheet(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	rows, err := loadBarcodeSheet(companyID)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil data barcode", err.Error())
		return
	}
	utils.SendSuccess(c, "Daftar barcode obat", rows)
}

func loadBarcodeSheet(companyID uuid.UUID) ([]barcodeSheetRow, error) {
	var rows []barcodeSheetRow
	err := database.DB.Raw(`
		SELECT p.id AS product_id, NULL::uuid AS conversion_id, p.code, p.name,
		       COALESCE(u.name, '') AS unit, 1 AS multiplier, COALESCE(p.barcode, '') AS barcode, 0 AS ord
		FROM products p LEFT JOIN units u ON u.id = p.base_unit_id
		WHERE p.company_id = ? AND p.deleted_at IS NULL
		UNION ALL
		SELECT p.id, uc.id, p.code, p.name, COALESCE(fu.name, ''), uc.multiplier, COALESCE(uc.barcode, ''), 1
		FROM unit_conversions uc
		JOIN products p ON p.id = uc.product_id
		LEFT JOIN units fu ON fu.id = uc.from_unit_id
		WHERE p.company_id = ? AND p.deleted_at IS NULL AND uc.deleted_at IS NULL
		ORDER BY code, ord, multiplier`, companyID, companyID).Scan(&rows).Error
	return rows, err
}

type barcodeImportRow struct {
	Line    int    `json:"line"`
	Code    string `json:"code"`
	Name    string `json:"name"`
	Unit    string `json:"unit"`
	Old     string `json:"old_barcode"`
	New     string `json:"new_barcode"`
	Status  string `json:"status"` // UBAH, SAMA, ERROR
	Message string `json:"message,omitempty"`

	productID    uuid.UUID
	conversionID *uuid.UUID
}

var barcodePattern = regexp.MustCompile(`^[A-Za-z0-9\-\.]{4,50}$`)

// POST /products/barcode-import (multipart "file", form "apply"=true untuk menyimpan).
// Tanpa apply hanya pratinjau: setiap baris diberi status UBAH / SAMA / ERROR.
func (h *MasterHandler) ImportProductBarcodes(c *gin.Context) {
	if isUserGudang(c) {
		utils.SendError(c, http.StatusForbidden, "Akses ditolak: impor barcode master produk hanya untuk Admin.", nil)
		return
	}
	companyID := c.MustGet("company_id").(uuid.UUID)
	apply := c.PostForm("apply") == "true"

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
	default:
		err = fmt.Errorf("format file tidak didukung, gunakan .xlsx atau .csv")
	}
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), nil)
		return
	}

	// Cari baris judul kolom: harus ada "Kode", "Satuan" dan "Barcode Baru"
	norm := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	hdr, colCode, colUnit, colNew := -1, -1, -1, -1
	for i, r := range grid {
		cc, cu, cn := -1, -1, -1
		for j, cell := range r {
			switch v := norm(cell); {
			case v == "kode obat" || v == "kode":
				cc = j
			case v == "satuan":
				cu = j
			case v == "barcode baru":
				cn = j
			}
		}
		if cc >= 0 && cu >= 0 && cn >= 0 {
			hdr, colCode, colUnit, colNew = i, cc, cu, cn
			break
		}
	}
	if hdr < 0 {
		utils.SendError(c, http.StatusBadRequest, "Kolom \"Kode Obat\", \"Satuan\" dan \"Barcode Baru\" tidak ditemukan. Gunakan template dari tombol Download Template.", nil)
		return
	}

	sheet, err := loadBarcodeSheet(companyID)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil data obat", err.Error())
		return
	}
	key := func(code, unit string) string { return strings.ToUpper(strings.TrimSpace(code)) + "|" + norm(unit) }
	byKey := map[string]barcodeSheetRow{}
	owner := map[string]string{} // barcode (upper) -> key pemilik saat ini
	for _, s := range sheet {
		k := key(s.Code, s.Unit)
		byKey[k] = s
		if b := strings.ToUpper(strings.TrimSpace(s.Barcode)); b != "" {
			owner[b] = k
		}
	}

	get := func(r []string, i int) string {
		if i < len(r) {
			return strings.TrimSpace(r[i])
		}
		return ""
	}
	var out []barcodeImportRow
	inFile := map[string]int{} // barcode baru -> baris pertama di file
	for i := hdr + 1; i < len(grid); i++ {
		r := grid[i]
		code, unit, nb := get(r, colCode), get(r, colUnit), get(r, colNew)
		if code == "" || nb == "" {
			continue // baris tanpa barcode baru diabaikan
		}
		nb = strings.TrimPrefix(nb, "'") // Excel kadang menyimpan angka panjang sebagai teks berawalan '
		row := barcodeImportRow{Line: i + 1, Code: code, Unit: unit, New: nb}
		s, ok := byKey[key(code, unit)]
		switch {
		case !ok:
			row.Status, row.Message = "ERROR", "Kode obat / satuan tidak ditemukan di master"
		case !barcodePattern.MatchString(nb):
			row.Status, row.Message = "ERROR", "Barcode hanya boleh huruf, angka, '-' atau '.', panjang 4–50"
		default:
			row.Name, row.Old = s.Name, s.Barcode
			row.productID, row.conversionID = s.ProductID, s.ConversionID
			up := strings.ToUpper(nb)
			if first, dup := inFile[up]; dup {
				row.Status, row.Message = "ERROR", fmt.Sprintf("Barcode sama dengan baris %d di file", first)
			} else if o, used := owner[up]; used && o != key(code, unit) {
				other := byKey[o]
				row.Status, row.Message = "ERROR", fmt.Sprintf("Barcode sudah dipakai %s (%s)", other.Name, other.Unit)
			} else if strings.EqualFold(nb, s.Barcode) {
				row.Status = "SAMA"
			} else {
				row.Status = "UBAH"
			}
			if row.Status != "ERROR" {
				inFile[up] = row.Line
			}
		}
		out = append(out, row)
	}
	if len(out) == 0 {
		utils.SendError(c, http.StatusBadRequest, "Tidak ada baris dengan kolom Barcode Baru yang diisi", nil)
		return
	}

	changed, errs := 0, 0
	for _, r := range out {
		if r.Status == "UBAH" {
			changed++
		} else if r.Status == "ERROR" {
			errs++
		}
	}
	if !apply {
		utils.SendSuccess(c, fmt.Sprintf("%d barcode akan diubah, %d sama, %d error", changed, len(out)-changed-errs, errs),
			gin.H{"rows": out, "changed": changed, "errors": errs})
		return
	}

	tx := database.DB.Begin()
	for _, r := range out {
		if r.Status != "UBAH" {
			continue
		}
		var res error
		if r.conversionID != nil {
			res = tx.Model(&models.UnitConversion{}).Where("id = ?", *r.conversionID).Update("barcode", r.New).Error
		} else {
			res = tx.Model(&models.Product{}).Where("id = ? AND company_id = ?", r.productID, companyID).Update("barcode", r.New).Error
		}
		if res != nil {
			tx.Rollback()
			utils.SendError(c, http.StatusInternalServerError, fmt.Sprintf("Gagal menyimpan barcode baris %d", r.Line), res.Error())
			return
		}
	}
	if !commitTx(c, tx) {
		return
	}
	utils.SendSuccess(c, fmt.Sprintf("%d barcode berhasil disimpan (%d baris error dilewati)", changed, errs),
		gin.H{"rows": out, "changed": changed, "errors": errs})
}
