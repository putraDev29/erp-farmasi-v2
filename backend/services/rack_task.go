package services

import (
	"log"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"farmasi/backend/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Tugas rak: isi ulang rak satuan kecil (eceran) dari rak satuan lebih besar (dus) bila sisanya menipis.
// Pemicunya sesudah transaksi stok (syncRack), bukan penjadwal. Rak tidak pernah memblokir penjualan.

// DefaultRackMinQty: batas isi ulang bila pengaturan rack_min_qty (GENERAL) belum diisi. Tugas muncul bila sisa <= batas.
const DefaultRackMinQty = 3.0

const rackEps = 0.0001

// RackError: kesalahan yang aman ditampilkan ke petugas (bukan kegagalan sistem).
type RackError string

func (e RackError) Error() string { return string(e) }

// RackTaskNotify diisi paket handlers (kirim ke HP gudang). Dipanggil beberapa detik sesudah tugas dibuat,
// ketika transaksi pembuatnya sudah commit; bila transaksi dibatalkan, tugasnya tidak ada dan panggilan tidak berefek.
var RackTaskNotify func(ids []uuid.UUID)

// RackLayoutUnit: satu satuan obat beserta rak dan isi raknya. Mult & Qty dalam satuan dasar.
type RackLayoutUnit struct {
	UnitID uuid.UUID
	Name   string
	Mult   float64 // isi satuan ini dalam satuan dasar
	Rack   string
	Qty    float64 // isi rak, dalam satuan dasar
	Open   float64 // sisa item dari dus yang sudah dibuka (satuan ini), siap dipindah ke rak; sudah dibatasi stok batch
}

// RackLayout: susunan rak satu obat di satu gudang, diurutkan dari satuan terkecil.
type RackLayout struct {
	CompanyID  uuid.UUID
	Units      []RackLayoutUnit
	Total      float64         // saldo gudang, satuan dasar
	Unplaced   float64         // saldo yang belum masuk rak mana pun
	Remainders []RackRemainder // sisa dus terbuka per batch (sudah dibatasi stok batch, tanpa batch kedaluwarsa)
}

// ReplenishPlan: Units[From] dibuka FromQty kali menjadi ToQty isi Units[To].
type ReplenishPlan struct {
	From, To       int
	FromQty, ToQty float64
}

// PlanReplenish menentukan rak mana yang perlu diisi ulang. Hanya satuan yang punya rak dan bukan yang terbesar.
// Sumber = satuan satu tingkat di atasnya, harus punya stok utuh (di rak atau belum ditempatkan) dan rasio bulat.
func PlanReplenish(units []RackLayoutUnit, unplaced, min float64) []ReplenishPlan {
	var plans []ReplenishPlan
	for i := 0; i+1 < len(units); i++ {
		u, src := units[i], units[i+1]
		if strings.TrimSpace(u.Rack) == "" || u.Mult <= 0 || src.Mult <= u.Mult {
			continue
		}
		if u.Qty/u.Mult > min+rackEps {
			continue
		}
		ratio := src.Mult / u.Mult
		if math.Abs(ratio-math.Round(ratio)) > 1e-6 || ratio < 2 {
			continue
		}
		if math.Floor((src.Qty+unplaced-u.Open*u.Mult)/src.Mult+1e-6) < 1 && u.Open < 1-rackEps {
			continue
		}
		plans = append(plans, ReplenishPlan{From: i + 1, To: i, FromQty: 1, ToQty: math.Round(ratio)})
	}
	return plans
}

// LoadRackLayout membaca susunan rak satu obat di satu gudang.
func LoadRackLayout(tx *gorm.DB, warehouseID, productID uuid.UUID) (*RackLayout, error) {
	var p models.Product
	if err := tx.Select("id", "company_id", "base_unit_id", "rack").First(&p, "id = ?", productID).Error; err != nil {
		return nil, err
	}
	if p.BaseUnitID == nil {
		return &RackLayout{CompanyID: p.CompanyID}, nil
	}
	var convs []models.UnitConversion
	var racks []models.UnitRack
	var stocks []models.RackStock
	if err := tx.Where("product_id = ?", productID).Find(&convs).Error; err != nil {
		return nil, err
	}
	if err := tx.Where("product_id = ?", productID).Find(&racks).Error; err != nil {
		return nil, err
	}
	if err := tx.Where("warehouse_id = ? AND product_id = ?", warehouseID, productID).Find(&stocks).Error; err != nil {
		return nil, err
	}
	rackOf := map[uuid.UUID]string{}
	for _, r := range racks {
		rackOf[r.UnitID] = r.Rack
	}
	qtyOf := map[uuid.UUID]float64{}
	placed := 0.0
	for _, s := range stocks {
		qtyOf[s.UnitID] += s.Qty
		placed += s.Qty
	}
	base := *p.BaseUnitID
	units := []RackLayoutUnit{{UnitID: base, Mult: 1, Rack: p.Rack, Qty: qtyOf[base]}}
	seen := map[uuid.UUID]bool{base: true}
	for _, c := range convs {
		if seen[c.FromUnitID] || c.Multiplier <= 0 {
			continue
		}
		seen[c.FromUnitID] = true
		units = append(units, RackLayoutUnit{UnitID: c.FromUnitID, Mult: c.Multiplier, Rack: rackOf[c.FromUnitID], Qty: qtyOf[c.FromUnitID]})
	}
	sort.SliceStable(units, func(i, j int) bool { return units[i].Mult < units[j].Mult })

	ids := make([]uuid.UUID, len(units))
	for i, u := range units {
		ids[i] = u.UnitID
	}
	var names []models.Unit
	if err := tx.Select("id", "name").Where("id IN ?", ids).Find(&names).Error; err != nil {
		return nil, err
	}
	nameOf := map[uuid.UUID]string{}
	for _, n := range names {
		nameOf[n.ID] = n.Name
	}
	for i := range units {
		units[i].Name = nameOf[units[i].UnitID]
	}
	var total float64
	if err := tx.Model(&models.StockBalance{}).Where("warehouse_id = ? AND product_id = ?", warehouseID, productID).
		Select("COALESCE(SUM(qty), 0)").Scan(&total).Error; err != nil {
		return nil, err
	}
	rems, err := loadRemainders(tx, warehouseID, productID, units)
	if err != nil {
		return nil, err
	}
	for _, r := range rems {
		for i := range units {
			if units[i].UnitID == r.UnitID {
				units[i].Open += r.Qty
			}
		}
	}
	return &RackLayout{CompanyID: p.CompanyID, Units: units, Total: total, Unplaced: math.Max(total-placed, 0), Remainders: rems}, nil
}

// RackMinQty: batas isi ulang perusahaan (pengaturan GENERAL / rack_min_qty), default 3.
func RackMinQty(tx *gorm.DB, companyID uuid.UUID) float64 {
	var v string
	tx.Raw(`SELECT value FROM settings WHERE company_id = ? AND "group" = 'GENERAL' AND key = 'rack_min_qty' AND deleted_at IS NULL LIMIT 1`, companyID).Scan(&v)
	if f, err := strconv.ParseFloat(strings.TrimSpace(v), 64); err == nil && f >= 0 {
		return f
	}
	return DefaultRackMinQty
}

// evaluateReplenish dipanggil dari syncRack sesudah setiap mutasi stok. Kegagalannya tidak boleh menggagalkan
// transaksi stok, jadi dijalankan dalam savepoint.
func evaluateReplenish(tx *gorm.DB, p StockMutationParams) {
	const sp = "rack_eval"
	if err := tx.SavePoint(sp).Error; err != nil {
		return
	}
	out, err := EvaluateRack(tx, p.WarehouseID, p.ProductID)
	if err != nil {
		log.Printf("[RackTask] gagal mengevaluasi rak: %v", err)
		tx.RollbackTo(sp)
		return
	}
	ScheduleRackOutcome(out)
}

// ScheduleRackNotify mengirim notifikasi tugas baru sesudah transaksi pemicunya sempat commit.
func ScheduleRackNotify(ids []uuid.UUID) {
	if len(ids) == 0 {
		return
	}
	go func() {
		time.Sleep(2 * time.Second)
		if RackTaskNotify != nil {
			RackTaskNotify(ids)
		}
	}()
}

// CreateReplenishTasks: evaluasi rak satu obat dan kembalikan id tugas isi ulang yang baru dibuat.
func CreateReplenishTasks(tx *gorm.DB, warehouseID, productID uuid.UUID) ([]uuid.UUID, error) {
	o, err := EvaluateRack(tx, warehouseID, productID)
	return o.Created, err
}

// createTasks membuat tugas isi ulang sesuai rencana (satu tugas terbuka per satuan tujuan).
func createTasks(tx *gorm.DB, lay *RackLayout, warehouseID, productID uuid.UUID, plans []ReplenishPlan) ([]uuid.UUID, error) {
	var created []uuid.UUID
	for _, pl := range plans {
		from, to := lay.Units[pl.From], lay.Units[pl.To]
		task := models.RackTask{
			CompanyID: lay.CompanyID, WarehouseID: warehouseID, ProductID: productID, Type: "REPLENISH",
			FromUnitID: from.UnitID, ToUnitID: to.UnitID, FromQty: pl.FromQty, ToQty: pl.ToQty,
			RackQty: to.Qty / to.Mult, Status: models.RackTaskNew,
		}
		// Sisa dus yang sudah terbuka dihabiskan lebih dulu; kalau tidak ada, batch ED terdekat yang layak jual
		for _, r := range lay.Remainders {
			if r.UnitID == to.UnitID {
				exp := r.ExpiredDate
				task.InstructedBatch, task.InstructedExpiry = r.BatchNumber, &exp
				break
			}
		}
		if task.InstructedBatch == "" {
			var b models.ProductBatch
			res := tx.Where("warehouse_id = ? AND product_id = ? AND current_qty - quarantine_qty >= ? AND expired_date >= ?",
				warehouseID, productID, from.Mult*pl.FromQty-rackEps, todayWIB()).
				Order("expired_date ASC, created_at ASC").Limit(1).Find(&b)
			if res.Error != nil {
				return created, res.Error
			}
			if res.RowsAffected > 0 {
				exp := b.ExpiredDate
				task.InstructedBatch, task.InstructedExpiry = b.BatchNumber, &exp
			}
		}
		// DO NOTHING: tugas terbuka untuk obat+satuan ini sudah ada (indeks unik parsial)
		ins := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&task)
		if ins.Error != nil {
			return created, ins.Error
		}
		if ins.RowsAffected > 0 {
			created = append(created, task.ID)
		}
	}
	return created, nil
}

func todayWIB() time.Time {
	y, m, d := time.Now().In(wib).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, wib)
}

// MoveRackStock memindahkan stok antar rak satuan dalam satu gudang: fromQty satuan besar dibuka menjadi
// satuan kecil. Saldo gudang tidak berubah. Sumber diambil dari rak satuan besar, kekurangannya dari
// stok yang belum ditempatkan. Mengembalikan jumlah satuan kecil yang bertambah.
func MoveRackStock(tx *gorm.DB, warehouseID, productID, fromUnit, toUnit uuid.UUID, fromQty float64) (float64, error) {
	return moveRack(tx, warehouseID, productID, fromUnit, toUnit, fromQty, false)
}

// MoveRackItems memindahkan sejumlah item satuan kecil (bukan dus utuh) dari rak satuan besar ke rak satuan kecil.
// Dipakai saat tugas selesai sebagian: hanya yang di-scan yang pindah, sisanya tetap di dus yang sudah terbuka.
func MoveRackItems(tx *gorm.DB, warehouseID, productID, fromUnit, toUnit uuid.UUID, items float64) (float64, error) {
	return moveRack(tx, warehouseID, productID, fromUnit, toUnit, items, true)
}

func moveRack(tx *gorm.DB, warehouseID, productID, fromUnit, toUnit uuid.UUID, fromQty float64, inItems bool) (float64, error) {
	if fromQty <= 0 {
		return 0, RackError("Jumlah harus lebih besar dari 0")
	}
	// kunci saldo supaya tidak bertabrakan dengan mutasi stok yang sedang berjalan
	var bal models.StockBalance
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("warehouse_id = ? AND product_id = ?", warehouseID, productID).First(&bal).Error; err != nil && err != gorm.ErrRecordNotFound {
		return 0, err
	}
	lay, err := LoadRackLayout(tx, warehouseID, productID)
	if err != nil {
		return 0, err
	}
	var f, t *RackLayoutUnit
	for i := range lay.Units {
		switch lay.Units[i].UnitID {
		case fromUnit:
			f = &lay.Units[i]
		case toUnit:
			t = &lay.Units[i]
		}
	}
	if f == nil || t == nil || f.Mult <= t.Mult {
		return 0, RackError("Satuan asal harus lebih besar dari satuan tujuan")
	}
	if ratio := f.Mult / t.Mult; math.Abs(ratio-math.Round(ratio)) > 1e-6 {
		return 0, RackError("Isi " + f.Name + " tidak habis dibagi " + t.Name + ", perbaiki konversi satuan di master item")
	}
	need := fromQty * f.Mult
	if inItems {
		need = fromQty * t.Mult
	}
	if f.Qty+lay.Unplaced+rackEps < need {
		return 0, RackError("Tidak ada " + f.Name + " utuh yang cukup di rak maupun di stok gudang")
	}
	take := math.Min(f.Qty, need)
	if take > 0 {
		if err := tx.Model(&models.RackStock{}).Where("warehouse_id = ? AND product_id = ? AND unit_id = ?", warehouseID, productID, fromUnit).
			Update("qty", gorm.Expr("qty - ?", take)).Error; err != nil {
			return 0, err
		}
	}
	res := tx.Model(&models.RackStock{}).Where("warehouse_id = ? AND product_id = ? AND unit_id = ?", warehouseID, productID, toUnit).
		Update("qty", gorm.Expr("qty + ?", need))
	if res.Error != nil {
		return 0, res.Error
	}
	if res.RowsAffected == 0 {
		if err := tx.Create(&models.RackStock{WarehouseID: warehouseID, ProductID: productID, UnitID: toUnit, Qty: need}).Error; err != nil {
			return 0, err
		}
	}
	return need / t.Mult, nil
}

// RackRemainder: sisa item dari dus terbuka untuk satu batch (satuan tujuan = UnitID).
type RackRemainder struct {
	UnitID      uuid.UUID
	BatchNumber string
	ExpiredDate time.Time
	Qty         float64
}

// loadRemainders membaca sisa dus terbuka, dibatasi stok bebas batch-nya; batch kedaluwarsa tidak dihitung.
func loadRemainders(tx *gorm.DB, warehouseID, productID uuid.UUID, units []RackLayoutUnit) ([]RackRemainder, error) {
	var rows []models.OpenBoxRemainder
	if err := tx.Where("warehouse_id = ? AND product_id = ? AND qty > 0", warehouseID, productID).Order("created_at ASC").Find(&rows).Error; err != nil || len(rows) == 0 {
		return nil, err
	}
	var batches []models.ProductBatch
	if err := tx.Where("warehouse_id = ? AND product_id = ?", warehouseID, productID).Find(&batches).Error; err != nil {
		return nil, err
	}
	free := map[string]models.ProductBatch{}
	for _, b := range batches {
		free[b.BatchNumber] = b
	}
	mult := map[uuid.UUID]float64{}
	for _, u := range units {
		mult[u.UnitID] = u.Mult
	}
	var out []RackRemainder
	for _, r := range rows {
		b, ok := free[r.BatchNumber]
		m := mult[r.ToUnitID]
		if !ok || m <= 0 || IsExpired(b.ExpiredDate) {
			continue
		}
		q := math.Min(r.Qty, math.Floor((b.CurrentQty-b.QuarantineQty)/m+1e-6))
		if q > 0 {
			out = append(out, RackRemainder{UnitID: r.ToUnitID, BatchNumber: r.BatchNumber, ExpiredDate: b.ExpiredDate, Qty: q})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ExpiredDate.Before(out[j].ExpiredDate) })
	return out, nil
}
