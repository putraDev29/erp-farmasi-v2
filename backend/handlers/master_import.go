package handlers

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// =====================================================================
// Pengaturan > Import Data: supplier, pelanggan, sales, dan item dari Excel / CSV.
//
// Pratinjau (POST .../parse) menjalankan proses yang sama persis dengan penyimpanan lalu dibatalkan,
// sehingga status tiap baris pasti sama dengan hasil simpannya. Baris yang salah dilewati, yang benar tersimpan.
// Impor hanya menyentuh data master: stok dan transaksi tidak berubah, tidak ada data master yang dihapus.
// =====================================================================

const (
	maxImportRecords = 1000
	maxImportLines   = 5000 // item dengan banyak satuan memakai beberapa baris
)

const (
	impNew   = "BARU"
	impEdit  = "UBAH"
	impSame  = "SAMA"
	impSkip  = "LEWATI"
	impError = "ERROR"
)

type importResult struct {
	Line    int      `json:"line"`
	Code    string   `json:"code"`
	Name    string   `json:"name"`
	Status  string   `json:"status"`
	Message string   `json:"message"`
	Notes   []string `json:"notes"` // peringatan, tidak menghalangi penyimpanan
}

type importRecord struct {
	ID         uuid.UUID
	Code, Name string
}

// importRun: satu kali proses impor dalam satu transaksi.
type importRun struct {
	c           *gin.Context
	tx          *gorm.DB
	companyID   uuid.UUID
	userID      uuid.UUID
	kind        *importKind
	update      bool // perbarui data yang sudah ada
	createRefs  bool // buat jenis / merek / satuan / grup / wilayah yang belum ada
	noCodeBC    bool // barcode kosong tetap kosong (tidak diisi kode item), untuk migrasi
	noWeight    bool // migrasi: item baru boleh tanpa berat (hanya SuperAdmin / Owner), dilengkapi bertahap
	byCode      map[string]importRecord
	byName      map[string][]importRecord
	fileCodes   map[string]bool
	done        map[uuid.UUID]int // data yang sudah diproses → nomor baris
	autoN       int
	refs        map[string]*importRefs
	createdRefs []string
	results     []importResult
	total       float64 // jumlah rupiah (saldo awal)
}

func importKey(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

func (r *importRun) index(rec importRecord) {
	if k := importKey(rec.Code); k != "" {
		r.byCode[k] = rec
	}
	r.byName[importKey(rec.Name)] = append(r.byName[importKey(rec.Name)], rec)
}

func (r *importRun) loadRecords(model interface{}) error {
	var recs []importRecord
	if err := r.tx.Model(model).Select("id, code, name").Where("company_id = ?", r.companyID).Order("created_at").Scan(&recs).Error; err != nil {
		return err
	}
	r.byCode, r.byName = map[string]importRecord{}, map[string][]importRecord{}
	for _, x := range recs {
		r.index(x)
	}
	r.autoN = len(recs)
	return nil
}

// find: data yang sudah ada menurut kode, atau menurut nama bila kode dikosongkan.
func (r *importRun) find(code, name string) (*importRecord, error) {
	if code != "" {
		if x, ok := r.byCode[importKey(code)]; ok {
			return &x, nil
		}
		return nil, nil
	}
	switch l := r.byName[importKey(name)]; len(l) {
	case 0:
		return nil, nil
	case 1:
		return &l[0], nil
	default:
		return nil, fmt.Errorf("ada %d data bernama \"%s\"; isi kolom kodenya supaya jelas yang mana", len(l), name)
	}
}

func (r *importRun) nextCode() string {
	for {
		r.autoN++
		code := fmt.Sprintf(r.kind.codeFormat, r.autoN)
		k := importKey(code)
		if _, used := r.byCode[k]; !used && !r.fileCodes[k] {
			return code
		}
	}
}

// ---------- Data rujukan (jenis, merek, satuan, grup, wilayah, supplier, sales) ----------

type importRefs struct {
	label  string
	byCode map[string]uuid.UUID
	byName map[string][]uuid.UUID
	names  map[uuid.UUID]string
	make   func(tx *gorm.DB, companyID uuid.UUID, name, code string) (uuid.UUID, error) // nil = tidak dibuat otomatis
	format string
	max    int
	n      int
}

func (f *importRefs) add(id uuid.UUID, code, name string) {
	if _, ok := f.names[id]; ok {
		return
	}
	if k := importKey(code); k != "" {
		if _, ok := f.byCode[k]; !ok {
			f.byCode[k] = id
		}
	}
	f.byName[importKey(name)] = append(f.byName[importKey(name)], id)
	f.names[id] = name
}

func createRefOf[T any](set func(*T, uuid.UUID, string, string) *uuid.UUID) func(*gorm.DB, uuid.UUID, string, string) (uuid.UUID, error) {
	return func(tx *gorm.DB, companyID uuid.UUID, name, code string) (uuid.UUID, error) {
		var rec T
		id := set(&rec, companyID, name, code)
		err := tx.Create(&rec).Error
		return *id, err
	}
}

func (r *importRun) refSet(name string) (*importRefs, error) {
	if f, ok := r.refs[name]; ok {
		return f, nil
	}
	f := &importRefs{byCode: map[string]uuid.UUID{}, byName: map[string][]uuid.UUID{}, names: map[uuid.UUID]string{}, max: 100}
	var model interface{}
	switch name {
	case "category":
		f.label, f.format, model = "jenis", "KAT-%03d", &models.Category{}
		f.make = createRefOf(func(x *models.Category, co uuid.UUID, n, code string) *uuid.UUID {
			x.CompanyID, x.Name, x.Code = co, n, code
			return &x.ID
		})
	case "brand":
		f.label, f.format, model = "merek", "MRK-%03d", &models.Brand{}
		f.make = createRefOf(func(x *models.Brand, co uuid.UUID, n, code string) *uuid.UUID {
			x.CompanyID, x.Name, x.Code = co, n, code
			return &x.ID
		})
	case "unit":
		f.label, f.format, f.max, model = "satuan", "STN-%02d", 50, &models.Unit{}
		f.make = createRefOf(func(x *models.Unit, co uuid.UUID, n, code string) *uuid.UUID {
			x.CompanyID, x.Name, x.Code = co, n, code
			return &x.ID
		})
	case "group":
		f.label, f.format, model = "grup pelanggan", "GRP-%02d", &models.CustomerGroup{}
		f.make = createRefOf(func(x *models.CustomerGroup, co uuid.UUID, n, code string) *uuid.UUID {
			x.CompanyID, x.Name, x.Code = co, n, code
			return &x.ID
		})
	case "territory":
		f.label, f.format, model = "wilayah", "WIL-%03d", &models.Territory{}
		f.make = createRefOf(func(x *models.Territory, co uuid.UUID, n, code string) *uuid.UUID {
			x.CompanyID, x.Name, x.Code = co, n, code
			return &x.ID
		})
	case "supplier":
		f.label, model = "supplier", &models.Supplier{}
	case "customer":
		f.label, model = "pelanggan", &models.Customer{}
	case "sales":
		f.label, model = "sales", &models.SalesRepresentative{}
	}
	var recs []importRecord
	q := r.tx.Model(model).Select("id, code, name").Where("company_id = ?", r.companyID)
	if (name == "sales" || name == "supplier") && !r.kind.opening {
		q = q.Where("is_active = true")
	}
	if err := q.Order("created_at").Scan(&recs).Error; err != nil {
		return nil, err
	}
	for _, x := range recs {
		f.add(x.ID, x.Code, x.Name)
	}
	f.n = len(recs)
	r.refs[name] = f
	return f, nil
}

// ref mencari data rujukan menurut kode atau nama; yang belum ada dibuat bila diizinkan.
func (r *importRun) ref(name, text string) (*uuid.UUID, error) {
	f, err := r.refSet(name)
	if err != nil {
		return nil, err
	}
	k := importKey(text)
	if id, ok := f.byCode[k]; ok {
		return &id, nil
	}
	if ids := f.byName[k]; len(ids) > 0 {
		if len(ids) > 1 && f.make == nil {
			return nil, fmt.Errorf("ada %d %s bernama \"%s\"; tulis kodenya", len(ids), f.label, text)
		}
		return &ids[0], nil
	}
	if f.make == nil || !r.createRefs {
		return nil, fmt.Errorf("%s \"%s\" belum ada di master", f.label, text)
	}
	text = strings.Join(strings.Fields(text), " ")
	if len([]rune(text)) > f.max {
		return nil, fmt.Errorf("nama %s terlalu panjang (maksimal %d huruf)", f.label, f.max)
	}
	code := ""
	if name == "unit" { // sama dengan form Satuan: kode = nama
		code = strings.TrimSpace(truncRunes(strings.ToUpper(text), 15))
		if _, used := f.byCode[importKey(code)]; used {
			code = ""
		}
	}
	for code == "" {
		f.n++
		code = fmt.Sprintf(f.format, f.n)
		if _, used := f.byCode[importKey(code)]; used {
			code = ""
		}
	}
	id, err := f.make(r.tx, r.companyID, text, code)
	if err != nil {
		return nil, err
	}
	f.add(id, code, text)
	r.createdRefs = append(r.createdRefs, f.label+" "+text)
	return &id, nil
}

func (r *importRun) refName(name string, id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	if f, err := r.refSet(name); err == nil {
		return f.names[*id]
	}
	return ""
}

// ---------- Pengisian kolom ----------

func importShow(v reflect.Value) string {
	if v.Kind() == reflect.Ptr {
		if v.IsNil() {
			return ""
		}
		v = v.Elem()
	}
	switch x := v.Interface().(type) {
	case time.Time:
		return x.UTC().Format("02/01/2006")
	case float64:
		return importNum(x)
	case bool:
		if x {
			return "Ya"
		}
		return "Tidak"
	}
	return fmt.Sprint(v.Interface())
}

func importChange(label, from, to string) string {
	if strings.TrimSpace(from) == "" {
		from = "(kosong)"
	}
	return fmt.Sprintf("%s: %s → %s", label, truncRunes(from, 60), truncRunes(to, 60))
}

// setImportField mengisi satu field; mengembalikan keterangan perubahan ("" = nilainya sama).
func setImportField(rec reflect.Value, col *importCol, val interface{}) string {
	f := rec.FieldByName(col.Key)
	old := importShow(f)
	if s, ok := val.(string); ok && col.Kind == impEnum && col.enumValue(old) == s {
		return "" // "KERAS" dan "OBAT_KERAS" sama artinya
	}
	if t, ok := val.(time.Time); ok {
		f.Set(reflect.ValueOf(&t))
	} else {
		f.Set(reflect.ValueOf(val))
	}
	if now := importShow(f); now != old {
		return importChange(col.Header, col.label(old), col.label(now))
	}
	return ""
}

// inRecord menjalankan satu data di dalam savepoint: data yang gagal tidak meninggalkan apa pun.
func (r *importRun) inRecord(res *importResult, fn func() error) {
	mark, code, autoN := len(r.createdRefs), res.Code, r.autoN
	err := r.tx.SavePoint("imp").Error
	if err == nil {
		err = fn()
	}
	if err == nil {
		return
	}
	res.Status, res.Message, res.Notes = impError, importErrText(err), nil
	res.Code, r.autoN = code, autoN // kode otomatisnya belum terpakai
	r.tx.RollbackTo("imp")
	if len(r.createdRefs) > mark { // rujukan yang ikut batal dibuat tidak boleh dipakai baris berikutnya
		r.createdRefs = r.createdRefs[:mark]
		r.refs = map[string]*importRefs{}
	}
}

func importErrText(err error) string {
	var de docErr
	s := err.Error()
	if !errors.As(err, &de) && strings.Contains(s, "SQLSTATE") {
		return "Gagal disimpan: " + s
	}
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ---------- Supplier, pelanggan, sales ----------

func runImportSimple[T any](r *importRun, lines []importLine, model *T,
	prepare func(rec *T, l importLine, isNew bool) (changes, fields, notes []string, err error),
	after func(rec *T) error) error {
	if err := r.loadRecords(model); err != nil {
		return err
	}
	for _, l := range lines {
		res := importResult{Line: l.n, Code: l.text("Code"), Name: l.text("Name")}
		r.inRecord(&res, func() error {
			if l.err != nil {
				return l.err
			}
			code := res.Code
			if isAutoCode(code) {
				code = ""
			}
			if code == "" && res.Name == "" {
				return errors.New("nama wajib diisi")
			}
			found, err := r.find(code, res.Name)
			if err != nil {
				return err
			}
			var rec T
			v := reflect.ValueOf(&rec).Elem()
			if found != nil {
				if first, dup := r.done[found.ID]; dup {
					return fmt.Errorf("sama dengan baris %d di file ini", first)
				}
				r.done[found.ID] = l.n
				res.Code = found.Code
				if res.Name == "" {
					res.Name = found.Name
				}
				if !r.update {
					res.Status, res.Message = impSkip, "Sudah ada, tidak diubah"
					if importKey(found.Name) != importKey(res.Name) && res.Name != "" {
						res.Notes = append(res.Notes, "Nama di sistem: "+found.Name)
					}
					return nil
				}
				if err := r.tx.Where("id = ? AND company_id = ?", found.ID, r.companyID).First(&rec).Error; err != nil {
					return err
				}
			} else {
				if res.Name == "" {
					return errors.New("nama wajib diisi")
				}
				if same := r.byName[importKey(res.Name)]; len(same) > 0 {
					res.Notes = append(res.Notes, fmt.Sprintf("Nama yang sama sudah ada dengan kode %s", same[0].Code))
				}
				if code == "" {
					code = r.nextCode()
				}
				v.FieldByName("ID").Set(reflect.ValueOf(uuid.New()))
				v.FieldByName("CompanyID").Set(reflect.ValueOf(r.companyID))
				v.FieldByName("Code").SetString(code)
				v.FieldByName("IsActive").SetBool(true)
				res.Code = code
			}

			var changes, fields []string
			for i := range r.kind.cols {
				col := &r.kind.cols[i]
				val, ok := l.vals[col.Key]
				if !ok || col.Special {
					continue
				}
				if ch := setImportField(v, col, val); ch != "" {
					changes, fields = append(changes, ch), append(fields, col.Key)
				}
			}
			ch, fl, notes, err := prepare(&rec, l, found == nil)
			if err != nil {
				return err
			}
			changes, fields, res.Notes = append(changes, ch...), append(fields, fl...), append(res.Notes, notes...)
			id := v.FieldByName("ID").Interface().(uuid.UUID)
			name := v.FieldByName("Name").String()
			res.Name = name
			if found != nil {
				if len(changes) == 0 {
					res.Status = impSame
					return nil
				}
				if err := r.tx.Model(&rec).Select(fields).Updates(&rec).Error; err != nil {
					return err
				}
				res.Status, res.Message = impEdit, strings.Join(changes, "; ")
				return nil
			}
			if err := r.tx.Omit(clause.Associations).Create(&rec).Error; err != nil {
				return err
			}
			if after != nil {
				if err := after(&rec); err != nil {
					return err
				}
			}
			res.Status = impNew
			r.done[id] = l.n
			r.index(importRecord{ID: id, Code: code, Name: name})
			return nil
		})
		r.results = append(r.results, res)
	}
	return nil
}

func importSuppliers(r *importRun, lines []importLine) error {
	return runImportSimple(r, lines, &models.Supplier{}, func(s *models.Supplier, l importLine, isNew bool) (ch, fl, notes []string, err error) {
		// Nomor izin PBF terisi berarti memang PBF, kecuali kolomnya diisi sendiri
		if _, set := l.vals["IsPBF"]; !set && !s.IsPBF && l.text("PBFLicenseNo") != "" {
			s.IsPBF = true
			ch, fl = append(ch, "PBF: Tidak → Ya"), append(fl, "IsPBF")
		}
		return
	}, nil)
}

func importCustomers(r *importRun, lines []importLine) error {
	return runImportSimple(r, lines, &models.Customer{}, func(cu *models.Customer, l importLine, isNew bool) (ch, fl, notes []string, err error) {
		if t := l.text("group"); t != "" {
			id, e := r.ref("group", t)
			if e != nil {
				return nil, nil, nil, e
			}
			if !sameUUID(cu.CustomerGroupID, id) {
				ch, fl = append(ch, importChange("Grup", r.refName("group", cu.CustomerGroupID), t)), append(fl, "CustomerGroupID")
				cu.CustomerGroupID = id
			}
		}
		if _, set := l.vals["PharmacyType"]; set {
			if f := cu.PharmacyType != "UMUM"; f != cu.IsPharmacyFacility {
				cu.IsPharmacyFacility = f
				ch, fl = append(ch, importChange("Sarana farmasi", importShow(reflect.ValueOf(!f)), importShow(reflect.ValueOf(f)))), append(fl, "IsPharmacyFacility")
			}
		}
		var terr, sales *uuid.UUID
		if t := l.text("territory"); t != "" && (isNew || r.createRefsHas("territory", t)) {
			if terr, err = r.ref("territory", t); err != nil {
				return
			}
		}
		if t := l.text("sales"); t != "" {
			if sales, err = r.ref("sales", t); err != nil {
				return
			}
		}
		if !isNew {
			// Wilayah & penanggung jawab menentukan insentif dan punya aturan kunci sendiri
			if (l.text("territory") != "" && !sameUUID(cu.TerritoryID, terr)) || (sales != nil && !sameUUID(cu.SalesRepID, sales)) {
				notes = append(notes, "Wilayah / sales pelanggan lama tidak diubah lewat impor; pindahkan lewat Pelanggan atau Insentif Sales")
			}
			return
		}
		if cu.PharmacyType == "" {
			cu.PharmacyType = "UMUM"
		}
		cu.CustomerStatus = "Terdaftar"
		cu.TerritoryID, cu.SalesRepID = terr, sales
		if sales == nil {
			cu.SalesRepID = defaultSalesForTerritory(r.tx, r.companyID, terr)
		}
		if cu.SalesRepID != nil {
			now := time.Now()
			cu.SalesAssignedAt = &now
		}
		return
	}, nil)
}

// createRefsHas: rujukan sudah ada di master (tanpa membuat yang baru).
func (r *importRun) createRefsHas(name, text string) bool {
	f, err := r.refSet(name)
	if err != nil {
		return false
	}
	_, c := f.byCode[importKey(text)]
	return c || len(f.byName[importKey(text)]) > 0
}

func importSalesReps(r *importRun, lines []importLine) error {
	// Atasan diproses lebih dulu supaya boleh berada di file yang sama, urutan baris bebas
	sort.SliceStable(lines, func(i, j int) bool {
		return models.SalesLevelRank(normSalesLevel(lines[i].text("level"))) > models.SalesLevelRank(normSalesLevel(lines[j].text("level")))
	})
	return runImportSimple(r, lines, &models.SalesRepresentative{}, func(s *models.SalesRepresentative, l importLine, isNew bool) (ch, fl, notes []string, err error) {
		level := l.text("level")
		target, hasTarget := l.vals["target"].(float64)
		var parent, terr *uuid.UUID
		if t := l.text("parent"); t != "" {
			if parent, err = r.ref("sales", t); err != nil {
				return nil, nil, nil, fmt.Errorf("atasan: %w", err)
			}
		}
		if t := l.text("territory"); t != "" && (isNew || r.createRefsHas("territory", t)) {
			if terr, err = r.ref("territory", t); err != nil {
				return
			}
		}
		if !isNew {
			if (level != "" && normSalesLevel(level) != normSalesLevel(s.Level)) || (parent != nil && !sameUUID(parent, s.ParentID)) ||
				(l.text("territory") != "" && !sameUUID(terr, s.TerritoryID)) || (hasTarget && target != s.MonthlyTarget) {
				notes = append(notes, "Level, atasan, wilayah, dan target sales lama tidak diubah lewat impor karena menentukan insentif; ubah lewat Master Sales")
			}
			return
		}
		s.Level, s.ParentID, s.TerritoryID, s.MonthlyTarget = level, parent, terr, target
		err = validateSalesStructure(r.tx, r.companyID, s)
		return
	}, func(s *models.SalesRepresentative) error {
		if f, err := r.refSet("sales"); err == nil {
			f.add(s.ID, s.Code, s.Name)
		}
		return recordSalesHistory(r.tx, s, r.userID, structureSince)
	})
}

// ---------- Endpoint ----------

// importKindFor memeriksa jenis impor dan hak pelakunya; nil = permintaan sudah ditolak.
func importKindFor(c *gin.Context) *importKind {
	kinds := importKinds
	if strings.Contains(c.FullPath(), "/initial-balances/") {
		kinds = openingImportKinds
	}
	k, ok := kinds[c.Param("kind")]
	if !ok {
		utils.SendError(c, http.StatusNotFound, "Jenis impor tidak dikenal", nil)
		return nil
	}
	// Data sales dibatasi per orang, sedangkan impor membaca dan mengubah seluruh master
	if isUserPelanggan(c) || isUserGudang(c) || salesScopeOf(c) != nil {
		utils.SendError(c, http.StatusForbidden, "Impor data master hanya untuk Admin", nil)
		return nil
	}
	if k.slug == "sales" && denyIncentiveAdmin(c) {
		return nil
	}
	return k
}

// GET /settings/import/:kind — keterangan kolom.
func (h *MasterHandler) GetImportInfo(c *gin.Context) {
	k := importKindFor(c)
	if k == nil {
		return
	}
	cols := make([]gin.H, len(k.cols))
	for i := range k.cols {
		col := &k.cols[i]
		cols[i] = gin.H{"header": col.Header, "required": col.Need, "help": col.helpText(), "sample": k.sample(0, col.Key)}
	}
	utils.SendSuccess(c, "Keterangan impor", gin.H{"title": k.title, "notes": k.notes, "columns": cols, "max": maxImportRecords})
}

// GET /settings/import/:kind/template — contoh file.
func (h *MasterHandler) GetImportTemplate(c *gin.Context) {
	k := importKindFor(c)
	if k == nil {
		return
	}
	b, err := buildImportTemplate(k)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat contoh file", err.Error())
		return
	}
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="Contoh Import %s.xlsx"`, k.title))
	c.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", b)
}

// POST /settings/import/:kind/parse — pratinjau, tidak ada yang tersimpan.
func (h *MasterHandler) PreviewImport(c *gin.Context) { h.runImport(c, false) }

// POST /settings/import/:kind — simpan. multipart: file, sheet, update, create_refs.
func (h *MasterHandler) ApplyImport(c *gin.Context) { h.runImport(c, true) }

func (h *MasterHandler) runImport(c *gin.Context, apply bool) {
	k := importKindFor(c)
	if k == nil {
		return
	}
	bad := func(msg string) { utils.SendError(c, http.StatusBadRequest, msg, nil) }
	fh, err := c.FormFile("file")
	if err != nil {
		bad("Pilih file Excel (.xlsx) atau CSV terlebih dahulu")
		return
	}
	if fh.Size > maxPaymentImportSize {
		bad("Ukuran file maksimal 5 MB")
		return
	}
	f, err := fh.Open()
	if err != nil {
		bad("File tidak dapat dibuka")
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxPaymentImportSize+1))
	if err != nil {
		bad("File tidak dapat dibaca")
		return
	}
	sheets, sheet, grid, err := readImportFile(strings.ToLower(filepath.Ext(fh.Filename)), data, c.PostForm("sheet"))
	if err != nil {
		bad(err.Error())
		return
	}
	lines, unknown, err := k.readLines(grid)
	if err != nil {
		if apply {
			bad(err.Error())
			return
		}
		// Sheet yang salah pilih: tetap kembalikan daftar sheet supaya bisa diganti
		utils.SendSuccess(c, err.Error(), gin.H{"sheets": sheets, "sheet": sheet, "problem": err.Error(), "rows": []importResult{}})
		return
	}

	r := &importRun{c: c, companyID: c.MustGet("company_id").(uuid.UUID), userID: c.MustGet("user_id").(uuid.UUID), kind: k,
		update: c.PostForm("update") == "true", createRefs: c.PostForm("create_refs") != "false" || c.PostForm("empty_barcode") == "true", // mode migrasi: jenis / merek / satuan baru selalu dibuat
		noWeight: c.PostForm("allow_no_weight") == "true" && isSuperCtx(c), noCodeBC: c.PostForm("empty_barcode") == "true",
		done: map[uuid.UUID]int{}, refs: map[string]*importRefs{}, fileCodes: map[string]bool{}}
	for _, l := range lines {
		r.fileCodes[importKey(l.text("Code"))] = true
	}
	r.tx = database.DB.Begin()
	defer r.tx.Rollback()
	// Dua impor bersamaan bergantian, supaya kode otomatis dan pemeriksaan dobel tetap benar
	if err := r.tx.Exec("SELECT pg_advisory_xact_lock(hashtext(?))", "master-import:"+r.companyID.String()).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal memulai impor", err.Error())
		return
	}
	if err := k.run(r, lines); err != nil {
		var de docErr
		if errors.As(err, &de) {
			if apply {
				bad(err.Error())
				return
			}
			utils.SendSuccess(c, err.Error(), gin.H{"sheets": sheets, "sheet": sheet, "problem": err.Error(), "rows": []importResult{}})
			return
		}
		utils.SendError(c, http.StatusInternalServerError, "Gagal memproses file, tidak ada yang tersimpan", err.Error())
		return
	}
	sort.SliceStable(r.results, func(i, j int) bool { return r.results[i].Line < r.results[j].Line })
	count := map[string]int{impNew: 0, impEdit: 0, impSame: 0, impSkip: 0, impError: 0}
	for _, x := range r.results {
		count[x.Status]++
	}
	out := gin.H{"sheets": sheets, "sheet": sheet, "rows": r.results, "count": count, "created_refs": r.createdRefs, "unknown_columns": unknown, "total": round2(r.total)}
	if !apply {
		utils.SendSuccess(c, "Pratinjau impor", out)
		return
	}
	if count[impNew]+count[impEdit] == 0 {
		bad("Tidak ada data baru atau perubahan yang bisa disimpan")
		return
	}
	if !commitTx(c, r.tx) {
		return
	}
	msg := fmt.Sprintf("%s: %d data baru, %d diperbarui", k.title, count[impNew], count[impEdit])
	if count[impError] > 0 {
		msg += fmt.Sprintf(", %d baris salah dilewati", count[impError])
	}
	c.Set("audit_doc_no", truncRunes(fmt.Sprintf("%s: %d baru, %d ubah", k.title, count[impNew], count[impEdit]), 60))
	utils.SendSuccess(c, msg, out)
}
