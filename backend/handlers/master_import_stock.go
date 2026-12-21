package handlers

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"farmasi/backend/models"
	"farmasi/backend/services"

	"github.com/google/uuid"
)

// Impor Stok Awal: stok obat yang sudah ada di data lama dimasukkan ke satu gudang tanpa dihitung ulang.
// Hasilnya BUKAN pembelian dan tidak langsung mengubah stok: dibuat satu lembar Stock Opname jenis SALDO AWAL
// (status draf) berisi semua baris, lengkap dengan hitungan "IMPOR". Stok dan jurnal (Debit Persediaan,
// Kredit Modal) baru dibukukan setelah lembar itu diajukan dan disetujui di menu Stock Opname.
func importOpeningStock(r *importRun, lines []importLine) error {
	if err := r.loadRecords(&models.Product{}); err != nil {
		return err
	}
	type prep struct {
		res     *importResult
		product uuid.UUID
		name    string
		batch   string
		ed      time.Time
		qty     float64
		note    string
	}
	var whName string
	var wh *models.Warehouse
	results := make([]*importResult, 0, len(lines))
	var rows []prep
	seen := map[string]int{}
	for _, l := range lines {
		res := &importResult{Line: l.n, Code: l.text("Code"), Name: ""}
		results = append(results, res)
		r.inRecord(res, func() error {
			if l.err != nil {
				return l.err
			}
			qty, _ := l.vals["qty"].(float64)
			ed, hasED := l.vals["ed"].(time.Time)
			batch := strings.TrimSpace(l.text("batch"))
			switch {
			case res.Code == "":
				return errors.New("kode item wajib diisi")
			case batch == "":
				return errors.New("no. batch wajib diisi")
			case len([]rune(batch)) > 100:
				return errors.New("no. batch terlalu panjang")
			case !hasED:
				return errors.New("ED wajib diisi")
			case qty <= 0:
				return errors.New("jumlah wajib diisi dan lebih dari 0")
			}
			g := strings.TrimSpace(l.text("warehouse"))
			if g == "" {
				return errors.New("gudang wajib diisi")
			}
			if whName == "" {
				var w models.Warehouse
				var ws []models.Warehouse
				if err := r.tx.Where("branch_id IN (SELECT id FROM branches WHERE company_id = ?) AND (LOWER(name) = LOWER(?) OR LOWER(code) = LOWER(?))", r.companyID, g, g).Find(&ws).Error; err != nil {
					return err
				}
				switch len(ws) {
				case 0:
					return fmt.Errorf("gudang \"%s\" tidak ditemukan", g)
				case 1:
					w = ws[0]
				default:
					return fmt.Errorf("ada %d gudang bernama \"%s\"; tulis kodenya", len(ws), g)
				}
				if !inViewBranches(r.c, w.BranchID) {
					return errors.New("gudang ini milik cabang lain; masuk ke cabangnya dulu")
				}
				wh, whName = &w, strings.ToLower(g)
			} else if strings.ToLower(g) != whName && !strings.EqualFold(g, wh.Code) && !strings.EqualFold(g, wh.Name) {
				return errors.New("satu file hanya untuk satu gudang (" + wh.Name + ")")
			}
			rec, err := r.find(res.Code, "")
			if err != nil {
				return err
			}
			if rec == nil {
				return fmt.Errorf("kode item \"%s\" belum ada di master", res.Code)
			}
			res.Name = rec.Name
			k := rec.ID.String() + "|" + strings.ToUpper(batch)
			if first, dup := seen[k]; dup {
				return fmt.Errorf("item dan batch yang sama sudah ada di baris %d", first)
			}
			seen[k] = l.n
			cur, cost, err := opnameStock(r.tx, wh.ID, rec.ID, batch)
			if err != nil {
				return err
			}
			var stock float64
			if err := r.tx.Raw("SELECT COALESCE(SUM(qty), 0) FROM stock_balances WHERE warehouse_id = ? AND product_id = ? AND deleted_at IS NULL", wh.ID, rec.ID).Scan(&stock).Error; err != nil {
				return err
			}
			if cur > qtyEps || stock > qtyEps {
				return fmt.Errorf("%s sudah punya stok di gudang ini (%s); stok awal hanya untuk obat yang belum punya stok", rec.Name, ffQty(stock))
			}
			if err := checkBatchED(r.tx, wh.ID, rec.ID, rec.Name, batch, ed); err != nil {
				return err
			}
			note := ""
			if cost <= 0 {
				res.Notes = append(res.Notes, "Harga beli item masih 0: isi harga beli di Master Item sebelum lembar disetujui")
			}
			rows = append(rows, prep{res: res, product: rec.ID, name: rec.Name, batch: batch, ed: ed, qty: round4(qty), note: note})
			res.Status = impNew
			return nil
		})
	}
	if len(rows) == 0 {
		for _, res := range results {
			r.results = append(r.results, *res)
		}
		return nil
	}
	// Satu lembar Stock Opname Saldo Awal untuk seluruh baris yang lolos
	err := func() error {
		if err := r.tx.Exec("SELECT id FROM warehouses WHERE id = ? FOR UPDATE", wh.ID).Error; err != nil {
			return err
		}
		ids := make([]uuid.UUID, 0, len(rows))
		for _, p := range rows {
			ids = append(ids, p.product)
		}
		no, err := services.GenerateDocNumber(r.tx, r.companyID, "OP")
		if err != nil {
			return err
		}
		op := models.StockOpname{CompanyID: r.companyID, BranchID: wh.BranchID, WarehouseID: wh.ID, OpnameNo: no, Date: time.Now(), Status: opnameDraft, Kind: "SALDO_AWAL", FreezeStock: true,
			Notes: "Impor stok awal dari data lama", Scope: "Saldo awal persediaan (impor)", CreatedBy: r.userID, CreatedByName: r.c.GetString("username")}
		if err := r.tx.Create(&op).Error; err != nil {
			return err
		}
		if err := opnameOverlap(r.tx, &op, ids); err != nil {
			return err
		}
		user := r.c.GetString("username")
		now := time.Now()
		for _, p := range rows {
			cur, cost, err := opnameStock(r.tx, wh.ID, p.product, p.batch)
			if err != nil {
				return err
			}
			ed := p.ed
			it := models.StockOpnameItem{OpnameID: op.ID, ProductID: p.product, BatchNumber: p.batch, ExpiredDate: &ed, SystemQty: cur, PhysicalQty: p.qty,
				DifferenceQty: round4(p.qty - cur), CostPerUnit: cost, TotalVariance: round2((p.qty - cur) * cost), CountedAt: &now, CountedByName: user}
			if err := r.tx.Create(&it).Error; err != nil {
				return err
			}
			cnt := models.StockOpnameCount{OpnameID: op.ID, ItemID: it.ID, CounterID: r.userID, CounterName: user, Qty: p.qty, InputQty: p.qty, Source: "IMPOR"}
			if err := r.tx.Create(&cnt).Error; err != nil {
				return err
			}
			p.res.Message = fmt.Sprintf("%s unit masuk lembar %s", importNum(p.qty), no)
		}
		return nil
	}()
	if err != nil {
		return err
	}
	for _, res := range results {
		r.results = append(r.results, *res)
	}
	return nil
}

func init() {
	k := &importKind{slug: "stok-awal", title: "Stok Awal", run: importOpeningStock,
		notes: []string{
			"Memasukkan stok yang sudah ada di data lama ke satu gudang, tanpa menghitung ulang. Satu baris per item dan batch.",
			"Item harus sudah ada di master. Jumlah dalam satuan terkecil. Satu file hanya untuk satu gudang.",
			"Hasilnya satu lembar Stock Opname jenis Saldo Awal berstatus draf. Stok dan jurnal (Debit Persediaan, Kredit Modal) baru dibukukan setelah lembar itu diajukan dan disetujui di menu Stock Opname. Bukan pembelian.",
			"Harga beli diambil dari master item; item berharga beli 0 tidak bisa disetujui.",
			"Item yang sudah punya stok di gudang itu ditolak; gunakan Stock Opname biasa untuk koreksi.",
			"Maksimal 1000 baris sekali impor; selebihnya bagi ke beberapa sheet.",
		},
		cols: []importCol{
			txt("Code", "Kode Item", 50, "Kode item di master", "Kode", "Kode Obat", "Kode Barang").must(),
			txt("warehouse", "Gudang", 100, "Nama atau kode gudang", "Nama Gudang").must(),
			txt("batch", "No. Batch", 100, "", "Batch", "Nomor Batch").must(),
			date("ed", "ED", "Tanggal ED", "Expired", "Kedaluwarsa").must(),
			num("qty", "Jumlah", 99_999_999, "Dalam satuan terkecil", "Stok", "Qty", "Stok Awal").must(),
		},
		samples: []map[string]interface{}{{"Code": "CONTOH-01", "warehouse": "Gudang APOTEK A", "batch": "BATCH01", "ed": "31/12/2027", "qty": 120}}}
	importKinds[k.slug] = k
}
