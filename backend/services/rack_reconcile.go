package services

import (
	"fmt"
	"log"
	"math"
	"strings"
	"time"

	"farmasi/backend/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Hook dari paket handlers (kirim ke HP / web). Dipanggil beberapa detik sesudah transaksi pemicunya commit.
var (
	RackTaskCancelNotify func(ids []uuid.UUID)
	RackAlertNotify      func(ids []uuid.UUID)
)

// RackOutcome: hasil evaluasi rak satu obat sesudah stok berubah.
type RackOutcome struct {
	Created   []uuid.UUID // tugas isi ulang baru
	Cancelled []uuid.UUID // tugas yang ditutup sistem
	Alerts    []uuid.UUID // peringatan stok baru untuk Purchasing & Admin
}

// EvaluateRack membuat tugas isi ulang yang dibutuhkan, menutup tugas yang sudah tidak berlaku, dan membuka atau
// menutup peringatan "rak menipis tanpa dus".
func EvaluateRack(tx *gorm.DB, warehouseID, productID uuid.UUID) (RackOutcome, error) {
	var out RackOutcome
	lay, err := LoadRackLayout(tx, warehouseID, productID)
	if err != nil {
		return out, err
	}
	min := RackMinQty(tx, lay.CompanyID)
	var plans []ReplenishPlan
	if len(lay.Units) >= 2 {
		plans = PlanReplenish(lay.Units, lay.Unplaced, min)
	}
	out.Cancelled, err = closeStaleTasks(tx, lay, warehouseID, productID, plans, min)
	if err != nil {
		return out, err
	}
	out.Created, err = createTasks(tx, lay, warehouseID, productID, plans)
	if err != nil {
		return out, err
	}
	out.Alerts, err = syncStockAlerts(tx, lay, warehouseID, productID, min)
	return out, err
}

func unitIndex(lay *RackLayout, id uuid.UUID) int {
	for i, u := range lay.Units {
		if u.UnitID == id {
			return i
		}
	}
	return -1
}

// wholeSourceBoxes: dus utuh yang bisa dibuka untuk mengisi satuan Units[to] (di rak dus + belum ditempatkan).
func wholeSourceBoxes(lay *RackLayout, to int) float64 {
	if to < 0 || to+1 >= len(lay.Units) {
		return 0
	}
	src := lay.Units[to+1]
	if src.Mult <= 0 {
		return 0
	}
	return math.Max(math.Floor((src.Qty+lay.Unplaced-lay.Units[to].Open*lay.Units[to].Mult)/src.Mult+1e-6), 0)
}

// closeStaleTasks menandai BATAL tugas terbuka yang tidak mungkin atau tidak perlu dikerjakan lagi:
//   - dus sumber sudah habis (terjual / karantina) → semua status, termasuk yang sedang dikerjakan;
//   - rak eceran sudah terisi di atas batas → hanya yang belum diambil (yang sedang dikerjakan boleh selesai);
//   - satuan atau rak tidak lagi diatur → hanya yang belum diambil.
func closeStaleTasks(tx *gorm.DB, lay *RackLayout, warehouseID, productID uuid.UUID, plans []ReplenishPlan, min float64) ([]uuid.UUID, error) {
	var open []models.RackTask
	if err := tx.Where("warehouse_id = ? AND product_id = ? AND status IN ?", warehouseID, productID, []string{models.RackTaskNew, models.RackTaskClaimed}).Find(&open).Error; err != nil {
		return nil, err
	}
	planned := map[uuid.UUID]bool{}
	for _, p := range plans {
		planned[lay.Units[p.To].UnitID] = true
	}
	var closed []uuid.UUID
	for _, t := range open {
		if planned[t.ToUnitID] {
			continue
		}
		note, force := "", false
		ti := unitIndex(lay, t.ToUnitID)
		switch {
		case ti < 0 || strings.TrimSpace(lay.Units[ti].Rack) == "":
			note = "Satuan atau rak eceran tidak lagi diatur di master item"
		case wholeSourceBoxes(lay, ti) < t.FromQty-1e-6 && lay.Units[ti].Open < 1-rackEps:
			note, force = "Dus sumber sudah habis, tidak ada yang bisa dibuka", true
		case lay.Units[ti].Qty/lay.Units[ti].Mult > min+rackEps:
			note = fmt.Sprintf("Rak eceran sudah terisi (sisa %g %s)", math.Round(lay.Units[ti].Qty/lay.Units[ti].Mult*1e4)/1e4, lay.Units[ti].Name)
		default:
			continue
		}
		if t.Status == models.RackTaskClaimed && !force {
			continue
		}
		now := time.Now()
		res := tx.Model(&models.RackTask{}).Where("id = ? AND status IN ?", t.ID, []string{models.RackTaskNew, models.RackTaskClaimed}).
			Updates(map[string]interface{}{"status": models.RackTaskCancel, "cancel_note": note, "cancelled_at": now})
		if res.Error != nil {
			return closed, res.Error
		}
		if res.RowsAffected > 0 {
			closed = append(closed, t.ID)
		}
	}
	return closed, nil
}

// syncStockAlerts: rak eceran ≤ batas, satuan lebih besar ada (rasio bulat), tetapi tidak ada satu pun dus utuh →
// peringatan terbuka (sekali per kondisi). Kondisi hilang → peringatan ditutup.
func syncStockAlerts(tx *gorm.DB, lay *RackLayout, warehouseID, productID uuid.UUID, min float64) ([]uuid.UUID, error) {
	active := map[uuid.UUID]float64{}
	for i := 0; i+1 < len(lay.Units); i++ {
		u, src := lay.Units[i], lay.Units[i+1]
		if strings.TrimSpace(u.Rack) == "" || u.Mult <= 0 || src.Mult <= u.Mult {
			continue
		}
		ratio := src.Mult / u.Mult
		if math.Abs(ratio-math.Round(ratio)) > 1e-6 || ratio < 2 {
			continue
		}
		if u.Qty/u.Mult > min+rackEps || wholeSourceBoxes(lay, i) >= 1 || u.Open >= 1-rackEps {
			continue
		}
		active[u.UnitID] = u.Qty / u.Mult
	}
	var open []models.RackStockAlert
	if err := tx.Where("warehouse_id = ? AND product_id = ? AND status = 'BUKA'", warehouseID, productID).Find(&open).Error; err != nil {
		return nil, err
	}
	have := map[uuid.UUID]bool{}
	for _, a := range open {
		if _, ok := active[a.UnitID]; ok {
			have[a.UnitID] = true
			continue
		}
		if err := tx.Model(&models.RackStockAlert{}).Where("id = ?", a.ID).
			Updates(map[string]interface{}{"status": "SELESAI", "resolved_at": time.Now()}).Error; err != nil {
			return nil, err
		}
	}
	var created []uuid.UUID
	for unit, qty := range active {
		if have[unit] {
			continue
		}
		a := models.RackStockAlert{CompanyID: lay.CompanyID, WarehouseID: warehouseID, ProductID: productID, UnitID: unit, RackQty: qty, TotalQty: lay.Total, Status: "BUKA"}
		ins := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&a)
		if ins.Error != nil {
			return created, ins.Error
		}
		if ins.RowsAffected > 0 {
			created = append(created, a.ID)
		}
	}
	return created, nil
}

// ScheduleRackOutcome mengirim notifikasi hasil evaluasi sesudah transaksi pemicunya sempat commit.
func ScheduleRackOutcome(o RackOutcome) {
	if len(o.Created) == 0 && len(o.Cancelled) == 0 && len(o.Alerts) == 0 {
		return
	}
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[RackTask] panic notifikasi: %v", r)
			}
		}()
		time.Sleep(2 * time.Second)
		if len(o.Created) > 0 && RackTaskNotify != nil {
			RackTaskNotify(o.Created)
		}
		if len(o.Cancelled) > 0 && RackTaskCancelNotify != nil {
			RackTaskCancelNotify(o.Cancelled)
		}
		if len(o.Alerts) > 0 && RackAlertNotify != nil {
			RackAlertNotify(o.Alerts)
		}
	}()
}

// CloseStaleRackTasks menutup tugas terbuka yang sudah tidak berlaku untuk satu obat (tanpa membuat tugas baru).
// Dipakai saat daftar tugas dibuka, untuk perubahan yang tidak lewat mutasi stok (mis. dus masuk karantina).
func CloseStaleRackTasks(tx *gorm.DB, warehouseID, productID uuid.UUID) ([]uuid.UUID, error) {
	lay, err := LoadRackLayout(tx, warehouseID, productID)
	if err != nil {
		return nil, err
	}
	min := RackMinQty(tx, lay.CompanyID)
	var plans []ReplenishPlan
	if len(lay.Units) >= 2 {
		plans = PlanReplenish(lay.Units, lay.Unplaced, min)
	}
	return closeStaleTasks(tx, lay, warehouseID, productID, plans, min)
}
