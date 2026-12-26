package handlers

import (
	"fmt"
	"io"
	"math"
	"net/http"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

const (
	datasheetMaxFileBytes = 15 << 20
	datasheetMaxRows      = 10000
)

type datasheetPriceChange struct {
	Field string  `json:"field"`
	Old   float64 `json:"old"`
	New   float64 `json:"new"`
}

type datasheetImportRow struct {
	Line    int                    `json:"line"`
	Code    string                 `json:"code"`
	Name    string                 `json:"name"`
	Unit    string                 `json:"unit"`
	Status  string                 `json:"status"` // UBAH | SAMA | ERROR
	Changes []datasheetPriceChange `json:"changes,omitempty"`
	Message string                 `json:"message"`
	Notes   []string               `json:"notes,omitempty"`
}

type datasheetImportResult struct {
	Sheets         []string             `json:"sheets"`
	Sheet          string               `json:"sheet"`
	Mode           string               `json:"mode"`
	CanViewCost    bool                 `json:"can_view_cost"`
	UnknownColumns []string             `json:"unknown_columns,omitempty"`
	Count          map[string]int       `json:"count"`
	Rows           []datasheetImportRow `json:"rows"`
}

func normalizeDatasheetMode(raw string) string {
	switch strings.ToUpper(strings.TrimSpace(raw)) {
	case "SATUAN":
		return "SATUAN"
	case "JUMLAH":
		return "JUMLAH"
	case "LEVEL_HARGA", "LEVEL":
		return "LEVEL_HARGA"
	default:
		return "SATU_HARGA"
	}
}

func applyDatasheetFilters(c *gin.Context, companyID uuid.UUID, showCost bool) *gorm.DB {
	search := strings.TrimSpace(c.Query("search"))
	keyword2 := strings.TrimSpace(c.Query("keyword2"))
	brandID := strings.TrimSpace(c.Query("brand_id"))
	sortBy := strings.ToLower(strings.TrimSpace(c.DefaultQuery("sort_by", "code")))
	sortDir := strings.ToUpper(utils.SortDir(c.DefaultQuery("sort_dir", "asc")))
	if sortDir != "DESC" {
		sortDir = "ASC"
	}

	q := database.DB.Model(&models.Product{}).
		Where("company_id = ?", companyID).
		Preload("BaseUnit").
		Preload("Conversions", "deleted_at IS NULL").
		Preload("Conversions.FromUnit").
		Preload("Prices", "deleted_at IS NULL AND customer_group_id IS NULL")

	if search != "" {
		like := "%" + search + "%"
		q = q.Where("name ILIKE ? OR code ILIKE ? OR barcode ILIKE ? OR sku ILIKE ?", like, like, like, like)
	}
	if keyword2 != "" {
		like := "%" + keyword2 + "%"
		q = q.Where(`(
			rack ILIKE ? OR
			EXISTS (SELECT 1 FROM unit_racks ur WHERE ur.product_id = products.id AND ur.deleted_at IS NULL AND ur.rack ILIKE ?) OR
			EXISTS (SELECT 1 FROM categories cat WHERE cat.id = products.category_id AND cat.deleted_at IS NULL AND cat.name ILIKE ?) OR
			EXISTS (SELECT 1 FROM units u WHERE u.id = products.base_unit_id AND u.deleted_at IS NULL AND (u.code ILIKE ? OR u.name ILIKE ?)) OR
			EXISTS (SELECT 1 FROM unit_conversions uc JOIN units u2 ON u2.id = uc.from_unit_id WHERE uc.product_id = products.id AND uc.deleted_at IS NULL AND u2.deleted_at IS NULL AND (u2.code ILIKE ? OR u2.name ILIKE ?))
		)`, like, like, like, like, like, like, like)
	}
	if brandID != "" && brandID != "ALL" && brandID != "Semua" {
		q = q.Where("brand_id = ?", brandID)
	}

	orderClause := "code " + sortDir
	switch sortBy {
	case "name":
		orderClause = "name " + sortDir
	case "purchase_price":
		if showCost {
			orderClause = "purchase_price " + sortDir
		}
	case "selling_price":
		orderClause = "selling_price " + sortDir
	case "rack":
		orderClause = "rack " + sortDir
	}
	return q.Order(orderClause)
}

// GET /api/v1/products/datasheet/export
// Ekspor daftar harga sesuai filter & Tipe Harga aktif di menu Datasheet.
// File hasil ekspor dapat diedit kolom harganya lalu diimpor kembali lewat Datasheet.
func (h *MasterHandler) ExportDatasheetPrices(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	showCost := canViewCost(c)
	mode := normalizeDatasheetMode(c.Query("price_type"))

	var products []models.Product
	if err := applyDatasheetFilters(c, companyID, showCost).Find(&products).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengambil data datasheet", err.Error())
		return
	}

	headers := []string{"Kode Item", "Nama Item", "Satuan", "Isi", "Barcode", "Tipe Harga"}
	if showCost {
		headers = append(headers, "Harga Pokok")
	}
	switch mode {
	case "JUMLAH":
		for i := 1; i <= 4; i++ {
			headers = append(headers, fmt.Sprintf("Min Qty %d", i), fmt.Sprintf("Harga %d", i))
		}
	case "LEVEL_HARGA":
		for i := 1; i <= 6; i++ {
			headers = append(headers, fmt.Sprintf("Harga Level %d", i))
		}
	default:
		headers = append(headers, "Harga Jual")
	}

	f := excelize.NewFile()
	const sheet = "Harga"
	_ = f.SetSheetName("Sheet1", sheet)

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "0F172A"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"E2E8F0"}, Pattern: 1},
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	textStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 49}) // @ agar kode/barcode tidak jadi angka ilmiah
	intStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 3})   // #,##0 tanpa titik desimal menggantung
	decStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 4})   // #,##0.00 khusus bila ada desimal

	for colIdx, hd := range headers {
		cell, _ := excelize.CoordinatesToCellName(colIdx+1, 1)
		_ = f.SetCellValue(sheet, cell, hd)
		_ = f.SetCellStyle(sheet, cell, cell, headerStyle)
		colName, _ := excelize.ColumnNumberToName(colIdx + 1)
		w := 16.0
		switch colIdx {
		case 0:
			w = 18
		case 1:
			w = 34
		case 2:
			w = 12
		case 3:
			w = 10
		case 4:
			w = 18
		case 5:
			w = 14
		}
		_ = f.SetColWidth(sheet, colName, colName, w)
	}
	_ = f.SetPanes(sheet, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"})

	rowIdx := 1
	for _, p := range products {
		baseUnitCode := ""
		var baseUnitID uuid.UUID
		if p.BaseUnit != nil {
			baseUnitCode = strings.TrimSpace(p.BaseUnit.Code)
			if baseUnitCode == "" {
				baseUnitCode = strings.TrimSpace(p.BaseUnit.Name)
			}
			baseUnitID = p.BaseUnit.ID
		} else if p.BaseUnitID != nil {
			baseUnitID = *p.BaseUnitID
		}

		// Index harga bertingkat per (unit_id, price_type, tier_index)
		type tierKey struct {
			unitID uuid.UUID
			pType  string
			tier   int
		}
		tierMap := map[tierKey]models.ProductPrice{}
		for _, pp := range p.Prices {
			if pp.CustomerGroupID != nil {
				continue
			}
			tierMap[tierKey{pp.UnitID, strings.ToUpper(pp.PriceType), pp.TierIndex}] = pp
		}

		type unitEntry struct {
			unitID  uuid.UUID
			code    string
			mult    float64
			barcode string
			buy     float64
			sell    float64
		}
		units := []unitEntry{
			{unitID: baseUnitID, code: baseUnitCode, mult: 1, barcode: p.Barcode, buy: p.PurchasePrice, sell: p.SellingPrice},
		}
		if mode != "SATU_HARGA" {
			convs := append([]models.UnitConversion{}, p.Conversions...)
			sort.Slice(convs, func(i, j int) bool { return convs[i].Multiplier < convs[j].Multiplier })
			for _, uc := range convs {
				ucCode := ""
				if uc.FromUnit != nil {
					ucCode = strings.TrimSpace(uc.FromUnit.Code)
					if ucCode == "" {
						ucCode = strings.TrimSpace(uc.FromUnit.Name)
					}
				}
				units = append(units, unitEntry{
					unitID:  uc.FromUnitID,
					code:    ucCode,
					mult:    uc.Multiplier,
					barcode: uc.Barcode,
					buy:     uc.PurchasePrice,
					sell:    uc.SellingPrice,
				})
			}
		}

		for _, u := range units {
			rowIdx++
			vals := []interface{}{p.Code, p.Name, u.code, u.mult, u.barcode, p.PricingType}
			if showCost {
				vals = append(vals, u.buy)
			}
			switch mode {
			case "JUMLAH":
				hasAny := false
				for i := 1; i <= 4; i++ {
					if _, ok := tierMap[tierKey{u.unitID, "JUMLAH", i}]; ok {
						hasAny = true
						break
					}
				}
				for i := 1; i <= 4; i++ {
					pp, ok := tierMap[tierKey{u.unitID, "JUMLAH", i}]
					if ok {
						vals = append(vals, pp.MinQty, pp.Price)
					} else if !hasAny && i == 1 {
						vals = append(vals, 1.0, u.sell)
					} else {
						vals = append(vals, nil, nil)
					}
				}
			case "LEVEL_HARGA":
				hasAny := false
				for i := 1; i <= 6; i++ {
					if _, ok := tierMap[tierKey{u.unitID, "LEVEL", i}]; ok {
						hasAny = true
						break
					}
				}
				for i := 1; i <= 6; i++ {
					pp, ok := tierMap[tierKey{u.unitID, "LEVEL", i}]
					if ok {
						vals = append(vals, pp.Price)
					} else if !hasAny && i == 1 {
						vals = append(vals, u.sell)
					} else {
						vals = append(vals, nil)
					}
				}
			default:
				vals = append(vals, u.sell)
			}

			for j, v := range vals {
				if v == nil {
					continue
				}
				cell, _ := excelize.CoordinatesToCellName(j+1, rowIdx)
				if j == 0 || j == 4 {
					_ = f.SetCellStyle(sheet, cell, cell, textStyle)
				} else if j == 3 || j >= 6 {
					style := intStyle
					if fv, ok := v.(float64); ok && fv != math.Trunc(fv) {
						style = decStyle
					}
					_ = f.SetCellStyle(sheet, cell, cell, style)
				}
				_ = f.SetCellValue(sheet, cell, v)
			}
		}
	}

	// Sheet petunjuk singkat
	const guide = "Petunjuk"
	_, _ = f.NewSheet(guide)
	notes := []string{
		"Panduan Update Harga via Datasheet",
		"1. Jangan mengubah kolom Kode Item, Satuan, dan Isi.",
		"2. Edit hanya angka pada kolom harga (Harga Pokok, Harga Jual, Min Qty/Harga, atau Harga Level).",
		"3. Biarkan sel kosong jika tidak ingin mengubah harga tersebut.",
		"4. Simpan file sebagai .xlsx lalu unggah melalui tombol Import Update Harga di menu Datasheet.",
		"5. Impor ini HANYA memperbarui harga; tipe harga, nama, barcode, rak, stok, dan harga khusus grup pelanggan tidak diubah.",
	}
	for i, line := range notes {
		cell, _ := excelize.CoordinatesToCellName(1, i+1)
		_ = f.SetCellValue(guide, cell, line)
	}
	_ = f.SetColWidth(guide, "A", "A", 105)

	buf, err := f.WriteToBuffer()
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat file Excel", err.Error())
		return
	}
	filename := fmt.Sprintf("datasheet-harga-%s-%s.xlsx", strings.ToLower(mode), time.Now().Format("20060102"))
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", buf.Bytes())
}

// POST /api/v1/products/datasheet/import/parse (pratinjau dry-run, tidak menyimpan perubahan)
func (h *MasterHandler) PreviewDatasheetPriceImport(c *gin.Context) {
	h.handleDatasheetPriceImport(c, true)
}

// POST /api/v1/products/datasheet/import (menerapkan perubahan harga untuk baris yang valid)
func (h *MasterHandler) ApplyDatasheetPriceImport(c *gin.Context) {
	h.handleDatasheetPriceImport(c, false)
}

func parseDatasheetNum(cell importCell) (float64, bool, error) {
	s := strings.TrimSpace(cell.s)
	if s == "" || s == "-" {
		return 0, false, nil
	}
	if strings.HasPrefix(s, "#") && (strings.HasSuffix(s, "!") || s == "#N/A" || s == "#NAME?") {
		return 0, false, fmt.Errorf("kesalahan rumus Excel (%s)", s)
	}
	var f float64
	var err error
	if cell.num {
		f, err = strconv.ParseFloat(s, 64)
	} else {
		f, err = parseImportAmount(s)
	}
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return 0, false, fmt.Errorf("\"%s\" bukan angka", truncRunes(s, 25))
	}
	if f < 0 {
		return 0, false, fmt.Errorf("tidak boleh negatif")
	}
	if f > importMoneyMax {
		return 0, false, fmt.Errorf("nilai terlalu besar")
	}
	return round2(f), true, nil
}

func findDatasheetSheetName(ext string, data []byte, want string) string {
	if want != "" || (ext != ".xlsx" && ext != ".xlsm") {
		return want
	}
	sheets, _, _, err := readImportFile(ext, data, "")
	if err != nil || len(sheets) == 0 {
		return want
	}
	for _, s := range sheets {
		if !strings.EqualFold(strings.TrimSpace(s), "Petunjuk") {
			return s
		}
	}
	return sheets[0]
}

func (h *MasterHandler) handleDatasheetPriceImport(c *gin.Context, dryRun bool) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	canEditCost := canViewCost(c)

	fh, err := c.FormFile("file")
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Pilih file Excel (.xlsx) atau CSV (.csv) terlebih dahulu", "")
		return
	}
	if fh.Size > datasheetMaxFileBytes {
		utils.SendError(c, http.StatusBadRequest, "Ukuran file maksimal 15 MB", "")
		return
	}
	ext := strings.ToLower(filepath.Ext(fh.Filename))
	file, err := fh.Open()
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "File tidak dapat dibuka", err.Error())
		return
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, datasheetMaxFileBytes+1))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "File tidak dapat dibaca", err.Error())
		return
	}
	if len(data) > datasheetMaxFileBytes {
		utils.SendError(c, http.StatusBadRequest, "Ukuran file maksimal 15 MB", "")
		return
	}

	wantSheet := findDatasheetSheetName(ext, data, strings.TrimSpace(c.PostForm("sheet")))
	sheets, sheet, grid, err := readImportFile(ext, data, wantSheet)
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, err.Error(), "")
		return
	}

	// Cari baris header (maks 10 baris pertama) yang memiliki kolom Kode Item
	headerIdx := -1
	for i := 0; i < len(grid) && i < 10; i++ {
		for _, cell := range grid[i] {
			hk := importHeaderKey(cell.s)
			if hk == "kodeitem" || hk == "kode" || hk == "kodeobat" || hk == "kodebarang" {
				headerIdx = i
				break
			}
		}
		if headerIdx >= 0 {
			break
		}
	}
	if headerIdx < 0 {
		utils.SendError(c, http.StatusBadRequest, "Kolom \"Kode Item\" tidak ditemukan. Gunakan file hasil Export Excel dari menu Datasheet.", "")
		return
	}

	// Petakan kolom yang dikenali
	colMap := map[int]string{}
	seenCol := map[string]bool{}
	var unknownCols []string
	hasLevel, hasQty, hasSell := false, false, false

	matchHeader := func(raw string) (string, bool) {
		hk := importHeaderKey(raw)
		switch hk {
		case "kodeitem", "kode", "kodeobat", "kodebarang":
			return "code", true
		case "namaitem", "nama", "namaobat", "namabarang":
			return "name", true
		case "satuan", "unit":
			return "unit", true
		case "isi", "konversi", "barcode", "tipeharga":
			return "info_" + hk, true
		case "hargapokok", "hargabeli", "hpp":
			return "buy", true
		case "hargajual":
			return "sell", true
		}
		for i := 1; i <= 6; i++ {
			if hk == fmt.Sprintf("hargalevel%d", i) || hk == fmt.Sprintf("level%d", i) {
				return fmt.Sprintf("level_%d", i), true
			}
		}
		for i := 1; i <= 4; i++ {
			if hk == fmt.Sprintf("minqty%d", i) || hk == fmt.Sprintf("jumlah%d", i) || hk == fmt.Sprintf("qty%d", i) {
				return fmt.Sprintf("qty_%d", i), true
			}
			if hk == fmt.Sprintf("harga%d", i) || hk == fmt.Sprintf("hargajual%d", i) {
				return fmt.Sprintf("qprice_%d", i), true
			}
		}
		return "", false
	}

	for j, cell := range grid[headerIdx] {
		s := strings.TrimSpace(cell.s)
		if s == "" {
			continue
		}
		key, ok := matchHeader(s)
		if !ok {
			unknownCols = append(unknownCols, truncRunes(s, 35))
			continue
		}
		if strings.HasPrefix(key, "info_") || key == "name" {
			continue
		}
		if seenCol[key] {
			utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Kolom \"%s\" muncul lebih dari satu kali.", s), "")
			return
		}
		seenCol[key] = true
		colMap[j] = key
		if strings.HasPrefix(key, "level_") {
			hasLevel = true
		} else if strings.HasPrefix(key, "qty_") || strings.HasPrefix(key, "qprice_") {
			hasQty = true
		} else if key == "sell" {
			hasSell = true
		}
	}

	if !seenCol["code"] {
		utils.SendError(c, http.StatusBadRequest, "Kolom \"Kode Item\" wajib ada.", "")
		return
	}
	mode := "SATU_HARGA_ATAU_SATUAN"
	if hasLevel {
		mode = "LEVEL_HARGA"
	} else if hasQty {
		mode = "JUMLAH"
	} else if !hasSell && !seenCol["buy"] {
		utils.SendError(c, http.StatusBadRequest, "Tidak ada kolom harga yang dikenali (Harga Pokok, Harga Jual, Min Qty/Harga, atau Harga Level).", "")
		return
	}

	// Muat semua produk perusahaan ke memori agar cepat dan akurat
	var products []models.Product
	if err := database.DB.
		Where("company_id = ?", companyID).
		Preload("BaseUnit").
		Preload("Conversions", "deleted_at IS NULL").
		Preload("Conversions.FromUnit").
		Preload("Prices", "deleted_at IS NULL AND customer_group_id IS NULL").
		Find(&products).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memuat data produk", err.Error())
		return
	}
	byCode := map[string]*models.Product{}
	for i := range products {
		byCode[strings.ToLower(strings.TrimSpace(products[i].Code))] = &products[i]
	}

	dataRowCount := 0
	for i := headerIdx + 1; i < len(grid); i++ {
		for _, cell := range grid[i] {
			if strings.TrimSpace(cell.s) != "" {
				dataRowCount++
				break
			}
		}
	}
	if dataRowCount == 0 {
		utils.SendError(c, http.StatusBadRequest, "Tidak ada baris data di bawah header kolom.", "")
		return
	}
	if dataRowCount > datasheetMaxRows {
		utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Jumlah baris melebihi batas maksimal %d baris.", datasheetMaxRows), "")
		return
	}

	result := datasheetImportResult{
		Sheets:         sheets,
		Sheet:          sheet,
		Mode:           mode,
		CanViewCost:    canEditCost,
		UnknownColumns: unknownCols,
		Count:          map[string]int{"UBAH": 0, "SAMA": 0, "ERROR": 0},
		Rows:           []datasheetImportRow{},
	}

	tx := database.DB.Begin()
	if tx.Error != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memulai transaksi database", tx.Error.Error())
		return
	}
	defer func() {
		if dryRun {
			tx.Rollback()
		}
	}()

	seenPair := map[string]int{}

	for i := headerIdx + 1; i < len(grid); i++ {
		rowCells := grid[i]
		lineNum := i + 1
		vals := map[string]importCell{}
		anyNonEmpty := false
		for j, cell := range rowCells {
			if strings.TrimSpace(cell.s) != "" {
				anyNonEmpty = true
			}
			if key, ok := colMap[j]; ok {
				vals[key] = cell
			}
		}
		if !anyNonEmpty {
			continue
		}

		code := strings.TrimSpace(vals["code"].s)
		unitRaw := strings.TrimSpace(vals["unit"].s)
		outRow := datasheetImportRow{
			Line: lineNum,
			Code: code,
			Unit: unitRaw,
		}

		if code == "" {
			outRow.Status = "ERROR"
			outRow.Message = "Kode Item kosong"
			result.Count["ERROR"]++
			result.Rows = append(result.Rows, outRow)
			continue
		}

		prod := byCode[strings.ToLower(code)]
		if prod == nil {
			outRow.Status = "ERROR"
			outRow.Message = fmt.Sprintf("Kode Item \"%s\" tidak ditemukan", code)
			result.Count["ERROR"]++
			result.Rows = append(result.Rows, outRow)
			continue
		}
		outRow.Name = prod.Name

		// Cocokkan satuan (base_unit atau unit_conversion)
		var conv *models.UnitConversion
		var unitID uuid.UUID
		baseCode, baseName := "", ""
		if prod.BaseUnit != nil {
			baseCode = strings.TrimSpace(prod.BaseUnit.Code)
			baseName = strings.TrimSpace(prod.BaseUnit.Name)
			unitID = prod.BaseUnit.ID
		} else if prod.BaseUnitID != nil {
			unitID = *prod.BaseUnitID
		}

		matchedUnitLabel := baseCode
		if matchedUnitLabel == "" {
			matchedUnitLabel = baseName
		}

		if unitRaw != "" {
			uKey := strings.ToLower(unitRaw)
			if uKey == strings.ToLower(baseCode) || uKey == strings.ToLower(baseName) {
				conv = nil
			} else {
				foundConv := false
				for ci := range prod.Conversions {
					uc := &prod.Conversions[ci]
					ucCode, ucName := "", ""
					if uc.FromUnit != nil {
						ucCode = strings.TrimSpace(uc.FromUnit.Code)
						ucName = strings.TrimSpace(uc.FromUnit.Name)
					}
					if (ucCode != "" && uKey == strings.ToLower(ucCode)) || (ucName != "" && uKey == strings.ToLower(ucName)) {
						conv = uc
						unitID = uc.FromUnitID
						matchedUnitLabel = ucCode
						if matchedUnitLabel == "" {
							matchedUnitLabel = ucName
						}
						foundConv = true
						break
					}
				}
				if !foundConv {
					outRow.Status = "ERROR"
					outRow.Message = fmt.Sprintf("Satuan \"%s\" tidak terdaftar pada item %s", unitRaw, prod.Code)
					result.Count["ERROR"]++
					result.Rows = append(result.Rows, outRow)
					continue
				}
			}
		}
		outRow.Unit = matchedUnitLabel

		pairKey := prod.ID.String() + "|" + unitID.String()
		if prevLine, dup := seenPair[pairKey]; dup {
			outRow.Status = "ERROR"
			outRow.Message = fmt.Sprintf("Duplikat item & satuan dengan baris %d", prevLine)
			result.Count["ERROR"]++
			result.Rows = append(result.Rows, outRow)
			continue
		}
		seenPair[pairKey] = lineNum

		// Parse kolom harga pada baris ini
		var parseErrs []string
		buyVal, hasBuy, err := parseDatasheetNum(vals["buy"])
		if err != nil {
			parseErrs = append(parseErrs, "Harga Pokok: "+err.Error())
		}
		if hasBuy && !canEditCost {
			hasBuy = false
			outRow.Notes = append(outRow.Notes, "Harga Pokok diabaikan (tidak memiliki akses HPP)")
		}

		sellVal, hasSellVal, err := parseDatasheetNum(vals["sell"])
		if err != nil {
			parseErrs = append(parseErrs, "Harga Jual: "+err.Error())
		}

		levelVals := map[int]float64{}
		if mode == "LEVEL_HARGA" {
			for k := 1; k <= 6; k++ {
				v, ok, e := parseDatasheetNum(vals[fmt.Sprintf("level_%d", k)])
				if e != nil {
					parseErrs = append(parseErrs, fmt.Sprintf("Harga Level %d: %s", k, e.Error()))
				} else if ok {
					levelVals[k] = v
				}
			}
		}

		qtyVals := map[int]float64{}
		qpriceVals := map[int]float64{}
		if mode == "JUMLAH" {
			for k := 1; k <= 4; k++ {
				qv, qok, qe := parseDatasheetNum(vals[fmt.Sprintf("qty_%d", k)])
				if qe != nil {
					parseErrs = append(parseErrs, fmt.Sprintf("Min Qty %d: %s", k, qe.Error()))
				} else if qok {
					qtyVals[k] = qv
				}
				pv, pok, pe := parseDatasheetNum(vals[fmt.Sprintf("qprice_%d", k)])
				if pe != nil {
					parseErrs = append(parseErrs, fmt.Sprintf("Harga %d: %s", k, pe.Error()))
				} else if pok {
					qpriceVals[k] = pv
				}
			}
		}

		if len(parseErrs) > 0 {
			outRow.Status = "ERROR"
			outRow.Message = strings.Join(parseErrs, "; ")
			result.Count["ERROR"]++
			result.Rows = append(result.Rows, outRow)
			continue
		}

		// Ambil harga lama
		curBuy := prod.PurchasePrice
		curSell := prod.SellingPrice
		if conv != nil {
			curBuy = conv.PurchasePrice
			curSell = conv.SellingPrice
		}
		newBuy := curBuy
		newSell := curSell
		var changes []datasheetPriceChange

		if hasBuy && buyVal != curBuy {
			changes = append(changes, datasheetPriceChange{Field: "Harga Pokok", Old: curBuy, New: buyVal})
			newBuy = buyVal
		}

		// Existing ProductPrice map for this unit (customer_group_id IS NULL)
		existingPrice := func(pType string, tier int) (models.ProductPrice, bool) {
			for _, pp := range prod.Prices {
				if pp.UnitID == unitID && pp.CustomerGroupID == nil && strings.EqualFold(pp.PriceType, pType) && pp.TierIndex == tier {
					return pp, true
				}
			}
			return models.ProductPrice{}, false
		}

		// Simpan perubahan ke DB di dalam tx (di-rollback otomatis bila dryRun)
		var rowSaveErr error

		switch mode {
		case "LEVEL_HARGA":
			for k := 1; k <= 6; k++ {
				nv, ok := levelVals[k]
				if !ok {
					continue
				}
				oldPP, existed := existingPrice("LEVEL", k)
				oldP := 0.0
				if existed {
					oldP = oldPP.Price
				} else if k == 1 {
					oldP = curSell
				}
				if nv != oldP {
					changes = append(changes, datasheetPriceChange{Field: fmt.Sprintf("Level %d", k), Old: oldP, New: nv})
					mk := importMarkup(newBuy, nv)
					if existed {
						if nv <= 0 {
							rowSaveErr = tx.Unscoped().Delete(&oldPP).Error
						} else {
							rowSaveErr = tx.Model(&oldPP).Updates(map[string]interface{}{
								"price":          nv,
								"markup_percent": mk,
							}).Error
						}
					} else if nv > 0 {
						rowSaveErr = tx.Create(&models.ProductPrice{
							ProductID:     prod.ID,
							UnitID:        unitID,
							PriceType:     "LEVEL",
							TierIndex:     k,
							MinQty:        1,
							MarkupPercent: mk,
							Price:         nv,
						}).Error
					}
					if rowSaveErr != nil {
						break
					}
				}
				if k == 1 && nv > 0 {
					newSell = nv
				}
			}

		case "JUMLAH":
			// Gabungkan tier lama dan tier baru untuk validasi urutan Min Qty
			type mergedTier struct {
				oldPP   models.ProductPrice
				existed bool
				qty     float64
				price   float64
				touched bool
			}
			tiers := map[int]*mergedTier{}
			for k := 1; k <= 4; k++ {
				oldPP, existed := existingPrice("JUMLAH", k)
				mt := &mergedTier{oldPP: oldPP, existed: existed, qty: oldPP.MinQty, price: oldPP.Price}
				qv, hasQ := qtyVals[k]
				pv, hasP := qpriceVals[k]
				if !hasQ && !hasP {
					if existed {
						tiers[k] = mt
					}
					continue
				}
				if hasQ {
					mt.qty = qv
					mt.touched = true
				}
				if hasP {
					mt.price = pv
					mt.touched = true
				}
				if !existed {
					if hasP && !hasQ {
						if k == 1 {
							mt.qty = 1
						} else if pv > 0 {
							rowSaveErr = fmt.Errorf("Min Qty %d wajib diisi bersama Harga %d", k, k)
							break
						}
					}
					if hasQ && !hasP {
						rowSaveErr = fmt.Errorf("Harga %d wajib diisi bersama Min Qty %d", k, k)
						break
					}
				}
				tiers[k] = mt
			}
			if rowSaveErr == nil {
				lastQty := 0.0
				for k := 1; k <= 4; k++ {
					mt, ok := tiers[k]
					if !ok || mt.price <= 0 {
						continue
					}
					if mt.qty <= lastQty {
						rowSaveErr = fmt.Errorf("Min Qty %d (%s) harus lebih besar dari tier sebelumnya (%s)", k, importNum(mt.qty), importNum(lastQty))
						break
					}
					lastQty = mt.qty
				}
			}
			if rowSaveErr == nil {
				for k := 1; k <= 4; k++ {
					mt, ok := tiers[k]
					if !ok || !mt.touched {
						continue
					}
					oldP := 0.0
					if mt.existed {
						oldP = mt.oldPP.Price
					} else if k == 1 {
						oldP = curSell
					}
					qtyChanged := mt.existed && mt.qty != mt.oldPP.MinQty
					priceChanged := mt.price != oldP
					if qtyChanged {
						changes = append(changes, datasheetPriceChange{Field: fmt.Sprintf("Min Qty %d", k), Old: mt.oldPP.MinQty, New: mt.qty})
					}
					if priceChanged {
						changes = append(changes, datasheetPriceChange{Field: fmt.Sprintf("Harga %d", k), Old: oldP, New: mt.price})
					}
					if qtyChanged || priceChanged {
						mk := importMarkup(newBuy, mt.price)
						if mt.existed {
							if mt.price <= 0 {
								rowSaveErr = tx.Unscoped().Delete(&mt.oldPP).Error
							} else {
								rowSaveErr = tx.Model(&mt.oldPP).Updates(map[string]interface{}{
									"min_qty":        mt.qty,
									"price":          mt.price,
									"markup_percent": mk,
								}).Error
							}
						} else if mt.price > 0 {
							rowSaveErr = tx.Create(&models.ProductPrice{
								ProductID:     prod.ID,
								UnitID:        unitID,
								PriceType:     "JUMLAH",
								TierIndex:     k,
								MinQty:        mt.qty,
								MarkupPercent: mk,
								Price:         mt.price,
							}).Error
						}
						if rowSaveErr != nil {
							break
						}
					}
					if k == 1 && mt.price > 0 {
						newSell = mt.price
					}
				}
			}

		default: // SATU_HARGA / SATUAN
			if hasSellVal && sellVal != curSell {
				changes = append(changes, datasheetPriceChange{Field: "Harga Jual", Old: curSell, New: sellVal})
				newSell = sellVal
				// Sinkronkan juga baris tier 1 non-grup bila ada (tidak mengubah price_type)
				for _, pt := range []string{"SATU_HARGA", "SATUAN"} {
					if oldPP, existed := existingPrice(pt, 1); existed {
						rowSaveErr = tx.Model(&oldPP).Updates(map[string]interface{}{
							"price":          newSell,
							"markup_percent": importMarkup(newBuy, newSell),
						}).Error
						break
					}
				}
			}
		}

		if rowSaveErr != nil {
			outRow.Status = "ERROR"
			outRow.Message = rowSaveErr.Error()
			result.Count["ERROR"]++
			result.Rows = append(result.Rows, outRow)
			continue
		}

		if len(changes) == 0 {
			outRow.Status = "SAMA"
			outRow.Message = "Tidak ada perubahan"
			result.Count["SAMA"]++
			result.Rows = append(result.Rows, outRow)
			continue
		}

		// Perbarui purchase_price / selling_price / markup_percent pada product atau unit_conversion
		if newBuy != curBuy || newSell != curSell {
			mk := importMarkup(newBuy, newSell)
			if conv != nil {
				rowSaveErr = tx.Model(conv).Updates(map[string]interface{}{
					"purchase_price": newBuy,
					"selling_price":  newSell,
					"markup_percent": mk,
				}).Error
			} else {
				rowSaveErr = tx.Model(prod).Updates(map[string]interface{}{
					"purchase_price": newBuy,
					"selling_price":  newSell,
					"markup_percent": mk,
				}).Error
			}
			if rowSaveErr != nil {
				outRow.Status = "ERROR"
				outRow.Message = rowSaveErr.Error()
				result.Count["ERROR"]++
				result.Rows = append(result.Rows, outRow)
				continue
			}
		}

		parts := make([]string, 0, len(changes))
		for _, ch := range changes {
			parts = append(parts, fmt.Sprintf("%s: %s → %s", ch.Field, importNum(ch.Old), importNum(ch.New)))
		}
		outRow.Status = "UBAH"
		outRow.Changes = changes
		outRow.Message = strings.Join(parts, "; ")
		result.Count["UBAH"]++
		result.Rows = append(result.Rows, outRow)
	}

	if !dryRun {
		if err := tx.Commit().Error; err != nil {
			utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan perubahan harga", err.Error())
			return
		}
	}

	msg := fmt.Sprintf("Pratinjau selesai: %d berubah, %d sama, %d error", result.Count["UBAH"], result.Count["SAMA"], result.Count["ERROR"])
	if !dryRun {
		msg = fmt.Sprintf("Update harga selesai: %d baris diperbarui, %d tidak berubah, %d dilewati karena error", result.Count["UBAH"], result.Count["SAMA"], result.Count["ERROR"])
	}
	utils.SendSuccess(c, msg, result)
}
