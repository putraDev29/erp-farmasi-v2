package services

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"farmasi/backend/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type StockMutationParams struct {
	CompanyID    uuid.UUID
	BranchID     uuid.UUID
	WarehouseID  uuid.UUID
	ProductID    uuid.UUID
	DocType      string
	DocNo        string
	MovementType string // "IN" or "OUT"
	Qty          float64
	UnitCost     float64
	BatchNumber  string
	ExpiredDate  *time.Time
	Notes        string
	CreatedBy    uuid.UUID
	// ReverseAtCost: khusus pembatalan / retur pembelian. Barang keluar senilai UnitCost
	// (harga masuknya) dan rata-rata HPP dihitung ulang. Selain itu, barang keluar SELALU
	// dinilai dengan HPP rata-rata bergerak saat itu sehingga kartu stok, item faktur dan
	// jurnal persediaan memakai angka yang sama.
	ReverseAtCost bool
	// RespectHold: barang keluar tidak boleh memakai stok yang ditahan nota di Picker/Checker (lihat stock_hold.go).
	RespectHold bool
	// StrictBatch: barang keluar hanya dari BatchNumber yang disebut (kosong = hanya stok tanpa batch),
	// tidak dialihkan ke batch lain. Dipakai transfer, item keluar & pembatalan.
	StrictBatch bool
	// ExactBatch: barang masuk dicatat persis dengan batch & ED yang diberikan. Bila kosong, stok dicatat
	// tanpa batch (tidak menebak dari batch lain di gudang tujuan).
	ExactBatch bool
	// FromQuarantine: barang keluar mengambil stok karantina lebih dulu (pemusnahan & retur ke supplier).
	FromQuarantine bool
	// UnitID: bila diisi, Qty & UnitCost dalam satuan itu. Stok bergerak dalam satuan dasar dan hasil
	// potong batch dikembalikan lagi dalam satuan itu.
	UnitID *uuid.UUID
	// RackUnitID: satuan yang diambil dari rak bila Qty sudah satuan dasar (picking). Kosong = UnitID.
	RackUnitID *uuid.UUID
}

// isSaleOut: barang keluar ke pelanggan. Obat kedaluwarsa tidak boleh ikut keluar lewat jalur ini.
func (p StockMutationParams) isSaleOut() bool {
	return p.MovementType == "OUT" && (p.DocType == "SALE_INVOICE" || p.DocType == "SALES_DELIVERY")
}

// blocksQuarantine: stok karantina tidak boleh ikut keluar lewat penjualan maupun transfer.
func (p StockMutationParams) blocksQuarantine() bool {
	return p.isSaleOut() || p.MovementType == "OUT" && p.DocType == "TRANSFER_OUT"
}

var wib = time.FixedZone("WIB", 7*3600)

// IsExpired: ED sebelum hari ini (WIB). Pada tanggal ED-nya obat masih boleh dijual.
func IsExpired(exp time.Time) bool {
	y, m, d := time.Now().In(wib).Date()
	return exp.Before(time.Date(y, m, d, 0, 0, 0, 0, wib))
}

// BlockedStock: stok yang tidak boleh dijual (kedaluwarsa atau dikarantina) per gudang & obat.
func BlockedStock(tx *gorm.DB, productIDs []uuid.UUID) ([]HeldStock, error) {
	var rows []HeldStock
	if len(productIDs) == 0 {
		return rows, nil
	}
	err := tx.Raw("SELECT xb.warehouse_id, xb.product_id, SUM("+blockedExpr+") AS qty FROM product_batches xb WHERE xb.deleted_at IS NULL AND xb.current_qty > 0 AND xb.product_id IN ? GROUP BY 1, 2", productIDs).
		Scan(&rows).Error
	return rows, err
}

// BlockedQty: stok kedaluwarsa & karantina satu obat di satu gudang.
func BlockedQty(tx *gorm.DB, warehouseID, productID uuid.UUID) (float64, error) {
	rows, err := BlockedStock(tx, []uuid.UUID{productID})
	q := 0.0
	for _, r := range rows {
		if r.WarehouseID == warehouseID {
			q += r.Qty
		}
	}
	return q, err
}

type DeductedBatchResult struct {
	BatchNumber string
	ExpiredDate *time.Time
	Qty         float64
	CostPrice   float64
	Unbatched   bool // stok tanpa data batch (BatchNumber hanya tebakan dari saldo)
}

// GetAvailableBatchesFEFO retrieves active batches ordered by FEFO (earliest expiry first)
func GetAvailableBatchesFEFO(db *gorm.DB, warehouseID, productID uuid.UUID) ([]models.ProductBatch, error) {
	var batches []models.ProductBatch
	err := db.Where("warehouse_id = ? AND product_id = ? AND current_qty > 0", warehouseID, productID).
		Order("expired_date ASC, created_at ASC").
		Find(&batches).Error
	return batches, err
}

// MutateStockWithBatches performs concurrency-safe stock updates with moving average costing,
// batch management, and strict FEFO (First Expired, First Out) deduction for pharmacy compliance.
// It returns the updated StockBalance and the list of deducted batches (with quantities and EDs).
func MutateStockWithBatches(tx *gorm.DB, params StockMutationParams) (*models.StockBalance, []DeductedBatchResult, error) {
	if params.Qty <= 0 {
		return nil, nil, errors.New("kuantitas mutasi harus lebih besar dari 0")
	}
	if err := OpnameFreezeCheck(tx, params.WarehouseID, params.ProductID, params.DocType); err != nil {
		return nil, nil, err
	}
	mult := 1.0
	if params.UnitID != nil {
		mult = UnitMultiplier(tx, params.ProductID, *params.UnitID)
		params.Qty *= mult
		params.UnitCost /= mult
		if params.RackUnitID == nil {
			params.RackUnitID = params.UnitID
		}
	}
	// Mutasi stok selalu milik cabang pemilik gudang (bukan sekadar cabang user yang login)
	var whBranch models.Warehouse
	if err := tx.Select("id", "branch_id").First(&whBranch, "id = ?", params.WarehouseID).Error; err == nil && whBranch.BranchID != uuid.Nil {
		params.BranchID = whBranch.BranchID
	}

	var deductedBatches []DeductedBatchResult
	var balance models.StockBalance
	// Lock the stock balance row
	err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("warehouse_id = ? AND product_id = ?", params.WarehouseID, params.ProductID).
		First(&balance).Error

	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			if params.MovementType == "OUT" {
				return nil, nil, fmt.Errorf("stok tidak mencukupi di gudang ini (stok 0)")
			}
			// Create new record for IN
			balance = models.StockBalance{
				WarehouseID:  params.WarehouseID,
				ProductID:    params.ProductID,
				Qty:          params.Qty,
				ReservedQty:  0,
				AvailableQty: params.Qty,
				AvgCost:      params.UnitCost,
				BatchNumber:  params.BatchNumber,
				ExpiredDate:  params.ExpiredDate,
			}
			if err := tx.Create(&balance).Error; err != nil {
				return nil, nil, err
			}
		} else {
			return nil, nil, err
		}
	} else {
		// Existing balance
		if params.MovementType == "IN" {
			newQty := balance.Qty + params.Qty
			// Calculate moving average cost
			totalOldVal := balance.Qty * balance.AvgCost
			totalNewVal := params.Qty * params.UnitCost
			if newQty > 0 {
				balance.AvgCost = (totalOldVal + totalNewVal) / newQty
			}
			balance.Qty = newQty
			balance.AvailableQty = balance.Qty - balance.ReservedQty
			if params.BatchNumber != "" && (!params.ExactBatch || params.ExpiredDate != nil) {
				balance.BatchNumber = params.BatchNumber
			}
			if params.ExpiredDate != nil {
				balance.ExpiredDate = params.ExpiredDate
			}
		} else if params.MovementType == "OUT" {
			if params.RespectHold {
				held, err := HeldQty(tx, params.WarehouseID, params.ProductID, uuid.Nil)
				if err != nil {
					return nil, nil, err
				}
				if free := balance.AvailableQty - held; held > 0 && free+0.0001 < params.Qty {
					return nil, nil, fmt.Errorf("stok tidak mencukupi (Stok: %.2f, ditahan nota yang sedang disiapkan: %.2f, bisa dipakai: %.2f, diminta: %.2f)",
						balance.AvailableQty, held, max(free, 0), params.Qty)
				}
			}
			if params.isSaleOut() {
				if msg, err := saleExpiryBlock(tx, params, balance.AvailableQty); err != nil {
					return nil, nil, err
				} else if msg != "" {
					return nil, nil, errors.New(msg)
				}
			}
			if params.DocType == "TRANSFER_OUT" && !params.StrictBatch {
				if msg, err := quarantineShort(tx, params, balance.AvailableQty); err != nil {
					return nil, nil, err
				} else if msg != "" {
					return nil, nil, errors.New(msg)
				}
			}
			if params.StrictBatch {
				if msg, err := strictBatchShort(tx, params, balance.Qty); err != nil {
					return nil, nil, err
				} else if msg != "" {
					return nil, nil, errors.New(msg)
				}
			}
			if balance.AvailableQty < params.Qty {
				return nil, nil, fmt.Errorf("stok tidak mencukupi (Tersedia: %.2f, Diminta: %.2f)", balance.AvailableQty, params.Qty)
			}
			if params.ReverseAtCost && params.UnitCost > 0 {
				remainingQty := balance.Qty - params.Qty
				remainingVal := balance.Qty*balance.AvgCost - params.Qty*params.UnitCost
				if remainingQty > 0.00001 && remainingVal > 0 {
					balance.AvgCost = remainingVal / remainingQty
				}
			} else if balance.AvgCost > 0 {
				params.UnitCost = balance.AvgCost
			}
			balance.Qty -= params.Qty
			balance.AvailableQty = balance.Qty - balance.ReservedQty
		}

		if err := tx.Save(&balance).Error; err != nil {
			return nil, nil, err
		}
	}

	// ========================================================
	// FEFO (First Expired, First Out) BATCH LOGIC
	// ========================================================
	if params.MovementType == "IN" {
		// If inbound with batch info, record into ProductBatch
		batchNo := params.BatchNumber
		if batchNo == "" && !params.ExactBatch {
			batchNo = balance.BatchNumber
		}
		expDate := params.ExpiredDate
		if expDate == nil && !params.ExactBatch {
			expDate = balance.ExpiredDate
		}
		if expDate == nil && !params.ExactBatch {
			defaultExp := time.Now().AddDate(2, 0, 0)
			expDate = &defaultExp
		}

		if batchNo != "" && expDate != nil {
			var existingBatch models.ProductBatch
			errBatch := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
				Where("warehouse_id = ? AND product_id = ? AND batch_number = ?", params.WarehouseID, params.ProductID, batchNo).
				First(&existingBatch).Error

			if errBatch == nil {
				existingBatch.CurrentQty += params.Qty
				existingBatch.InitialQty += params.Qty
				if expDate != nil {
					existingBatch.ExpiredDate = *expDate
				}
				if err := tx.Save(&existingBatch).Error; err != nil {
					return nil, nil, err
				}
			} else {
				newBatch := models.ProductBatch{
					CompanyID:   params.CompanyID,
					BranchID:    params.BranchID,
					WarehouseID: params.WarehouseID,
					ProductID:   params.ProductID,
					BatchNumber: batchNo,
					ExpiredDate: *expDate,
					InitialQty:  params.Qty,
					CurrentQty:  params.Qty,
					CostPrice:   params.UnitCost,
					DocNo:       params.DocNo,
				}
				if err := tx.Create(&newBatch).Error; err != nil {
					return nil, nil, err
				}
			}
		}

		// Record StockMovement
		movement := models.StockMovement{
			CompanyID:    params.CompanyID,
			BranchID:     params.BranchID,
			WarehouseID:  params.WarehouseID,
			ProductID:    params.ProductID,
			DocType:      params.DocType,
			DocNo:        params.DocNo,
			MovementType: params.MovementType,
			Qty:          params.Qty,
			CostPerUnit:  params.UnitCost,
			TotalCost:    params.Qty * params.UnitCost,
			BalanceAfter: balance.Qty,
			BatchNumber:  batchNo,
			ExpiredDate:  expDate,
			Notes:        params.Notes,
			CreatedBy:    params.CreatedBy,
			CreatedAt:    time.Now(),
		}
		if err := tx.Create(&movement).Error; err != nil {
			return nil, nil, err
		}

	} else if params.MovementType == "OUT" {
		// Outbound: Deduct batches following target batch (if chosen by ED) first, or FEFO (Earliest Expired First)
		var batches []models.ProductBatch
		qBatch := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
			Where("warehouse_id = ? AND product_id = ? AND current_qty > 0", params.WarehouseID, params.ProductID)
		if params.BatchNumber != "" {
			// Order(clause.Expr) diabaikan GORM (tanpa ORDER BY sama sekali) → pakai klausa OrderBy
			qBatch = qBatch.Clauses(clause.OrderBy{Expression: clause.Expr{
				SQL:                "CASE WHEN batch_number = ? THEN 0 ELSE 1 END, expired_date ASC, created_at ASC",
				Vars:               []interface{}{params.BatchNumber},
				WithoutParentheses: true,
			}})
		} else {
			qBatch = qBatch.Order("expired_date ASC, created_at ASC")
		}
		if err := qBatch.Find(&batches).Error; err != nil {
			return nil, nil, err
		}

		// Self-healing fallback: if no batches found directly on product_id,
		// check if batches exist under related/original product_id (e.g. copied/duplicated or code match)
		if len(batches) == 0 && !params.StrictBatch {
			var p models.Product
			if tx.Unscoped().First(&p, params.ProductID).Error == nil {
				cleanCode := strings.TrimSuffix(p.Code, "-COPY")
				var relatedProd models.Product
				if tx.Unscoped().Where("(code = ? OR code = ?) AND id != ?", cleanCode, p.Code+"-COPY", params.ProductID).First(&relatedProd).Error == nil {
					qFallback := tx.Clauses(clause.Locking{Strength: "UPDATE"}).
						Where("warehouse_id = ? AND product_id = ? AND current_qty > 0", params.WarehouseID, relatedProd.ID)
					if params.BatchNumber != "" {
						qFallback = qFallback.Clauses(clause.OrderBy{Expression: clause.Expr{
							SQL:                "CASE WHEN batch_number = ? THEN 0 ELSE 1 END, expired_date ASC, created_at ASC",
							Vars:               []interface{}{params.BatchNumber},
							WithoutParentheses: true,
						}})
					} else {
						qFallback = qFallback.Order("expired_date ASC, created_at ASC")
					}
					qFallback.Find(&batches)
					if len(batches) > 0 {
						// Auto-migrate orphaned batches to the active product ID
						tx.Model(&models.ProductBatch{}).Where("product_id = ?", relatedProd.ID).Update("product_id", params.ProductID)
					}
				}
			}
		}

		if params.StrictBatch || params.isSaleOut() {
			keep := batches[:0]
			for _, b := range batches {
				if params.StrictBatch && b.BatchNumber != params.BatchNumber || params.isSaleOut() && IsExpired(b.ExpiredDate) {
					continue
				}
				keep = append(keep, b)
			}
			batches = keep
		}

		remainingQtyToDeduct := params.Qty
		current, picked := make([]float64, len(batches)), make([]float64, len(batches))
		var pickedQty map[string]float64
		if params.RespectHold {
			var errPick error
			if pickedQty, errPick = pickedByBatch(tx, params.WarehouseID, params.ProductID); errPick != nil {
				return nil, nil, errPick
			}
		}
		for i, b := range batches {
			current[i], picked[i] = b.CurrentQty, pickedQty[b.BatchNumber]
			switch q := min(b.QuarantineQty, b.CurrentQty); {
			case params.blocksQuarantine():
				current[i] -= q
			case !params.FromQuarantine: // stok bebas dipakai dulu, karantina paling akhir
				picked[i] += q
			}
		}
		take := planBatchTake(current, picked, params.Qty)

		for i := range batches {
			b := &batches[i]
			takeQty := take[i]
			if takeQty <= 0 {
				continue
			}

			b.CurrentQty -= takeQty
			quarantined := b.QuarantineQty
			if params.FromQuarantine {
				b.QuarantineQty = max(b.QuarantineQty-takeQty, 0)
			}
			b.QuarantineQty = min(b.QuarantineQty, b.CurrentQty)
			if err := tx.Save(b).Error; err != nil {
				return nil, nil, err
			}
			if used := quarantined - b.QuarantineQty; used > 0.0001 {
				if err := LogQuarantine(tx, b, "OUT", used, "", params.Notes, params.DocNo, params.CreatedBy); err != nil {
					return nil, nil, err
				}
			}

			remainingQtyToDeduct -= takeQty
			expCopy := b.ExpiredDate
			deductedBatches = append(deductedBatches, DeductedBatchResult{
				BatchNumber: b.BatchNumber,
				ExpiredDate: &expCopy,
				Qty:         takeQty,
				CostPrice:   params.UnitCost, // HPP rata-rata (bukan harga beli batch)
			})

			// Record StockMovement per batch
			tx.Create(&models.StockMovement{
				CompanyID:    params.CompanyID,
				BranchID:     params.BranchID,
				WarehouseID:  params.WarehouseID,
				ProductID:    params.ProductID,
				DocType:      params.DocType,
				DocNo:        params.DocNo,
				MovementType: "OUT",
				Qty:          takeQty,
				CostPerUnit:  params.UnitCost,
				TotalCost:    takeQty * params.UnitCost,
				BalanceAfter: balance.Qty + remainingQtyToDeduct, // Running balance reflection
				BatchNumber:  b.BatchNumber,
				ExpiredDate:  &expCopy,
				Notes:        fmt.Sprintf("%s (FEFO Batch: %s, ED: %s)", params.Notes, b.BatchNumber, b.ExpiredDate.Format("02/01/2006")),
				CreatedBy:    params.CreatedBy,
				CreatedAt:    time.Now(),
			})
		}

		// If remaining qty could not be matched by explicit ProductBatch records (e.g. legacy stock)
		if remainingQtyToDeduct > 0 {
			batchNo := balance.BatchNumber
			legacyExp := balance.ExpiredDate
			if batchNo == "" || params.StrictBatch || (params.isSaleOut() && legacyExp != nil && IsExpired(*legacyExp)) {
				batchNo, legacyExp = "DEFAULT", nil
			}
			deductedBatches = append(deductedBatches, DeductedBatchResult{
				BatchNumber: batchNo,
				ExpiredDate: legacyExp,
				Qty:         remainingQtyToDeduct,
				CostPrice:   params.UnitCost,
				Unbatched:   true,
			})
			tx.Create(&models.StockMovement{
				CompanyID:    params.CompanyID,
				BranchID:     params.BranchID,
				WarehouseID:  params.WarehouseID,
				ProductID:    params.ProductID,
				DocType:      params.DocType,
				DocNo:        params.DocNo,
				MovementType: "OUT",
				Qty:          remainingQtyToDeduct,
				CostPerUnit:  params.UnitCost,
				TotalCost:    remainingQtyToDeduct * params.UnitCost,
				BalanceAfter: balance.Qty,
				BatchNumber:  batchNo,
				ExpiredDate:  legacyExp,
				Notes:        params.Notes,
				CreatedBy:    params.CreatedBy,
				CreatedAt:    time.Now(),
			})
		}

		// Update StockBalance header to point to next available FEFO batch
		var nextEarliest models.ProductBatch
		if errNext := tx.Where("warehouse_id = ? AND product_id = ? AND current_qty > 0", params.WarehouseID, params.ProductID).
			Order("expired_date ASC, created_at ASC").
			First(&nextEarliest).Error; errNext == nil {
			balance.BatchNumber = nextEarliest.BatchNumber
			expCopy := nextEarliest.ExpiredDate
			balance.ExpiredDate = &expCopy
			tx.Save(&balance)
		}
	}

	if err := syncRack(tx, params, balance.Qty); err != nil {
		return nil, nil, err
	}

	for i := range deductedBatches {
		deductedBatches[i].Qty /= mult
		deductedBatches[i].CostPrice *= mult
	}

	return &balance, deductedBatches, nil
}

// saleExpiryBlock: pesan penolakan bila penjualan memakai batch kedaluwarsa atau stok layak jual tidak cukup.
func saleExpiryBlock(tx *gorm.DB, p StockMutationParams, available float64) (string, error) {
	var name string
	tx.Raw("SELECT name FROM products WHERE id = ?", p.ProductID).Scan(&name)
	if p.BatchNumber != "" {
		var b models.ProductBatch
		res := tx.Where("warehouse_id = ? AND product_id = ? AND batch_number = ? AND current_qty > 0", p.WarehouseID, p.ProductID, p.BatchNumber).Limit(1).Find(&b)
		if res.Error != nil {
			return "", res.Error
		}
		if res.RowsAffected > 0 && IsExpired(b.ExpiredDate) {
			return fmt.Sprintf("%s batch %s sudah KEDALUWARSA (%s), tidak boleh dijual. Pilih batch lain.", name, b.BatchNumber, b.ExpiredDate.In(wib).Format("02/01/2006")), nil
		}
		if free := b.CurrentQty - b.QuarantineQty; res.RowsAffected > 0 && b.QuarantineQty > 0 && free+0.0001 < p.Qty {
			return fmt.Sprintf("%s batch %s sedang DIKARANTINA %g (bisa dijual %g, diminta %g). Pilih batch lain atau lepas karantinanya.", name, b.BatchNumber, b.QuarantineQty, max(free, 0), p.Qty), nil
		}
	}
	expired, err := BlockedQty(tx, p.WarehouseID, p.ProductID)
	if err != nil || expired <= 0 {
		return "", err
	}
	held := 0.0
	if p.RespectHold {
		if held, err = HeldQty(tx, p.WarehouseID, p.ProductID, uuid.Nil); err != nil {
			return "", err
		}
	}
	if free := available - expired - held; free+0.0001 < p.Qty {
		return fmt.Sprintf("Stok %s yang layak jual tidak cukup (stok %g, kedaluwarsa/karantina %g, ditahan nota %g, bisa dijual %g, diminta %g). Obat kedaluwarsa atau dikarantina tidak boleh dijual.",
			name, available, expired, held, max(free, 0), p.Qty), nil
	}
	return "", nil
}

// strictBatchShort: pesan penolakan bila batch yang diminta (atau stok tanpa batch) tidak cukup.
func strictBatchShort(tx *gorm.DB, p StockMutationParams, balanceQty float64) (string, error) {
	var r struct{ Total, Chosen, Quarantine float64 }
	if err := tx.Raw(`SELECT COALESCE(SUM(current_qty), 0) AS total, COALESCE(SUM(current_qty) FILTER (WHERE batch_number = ?), 0) AS chosen,
			COALESCE(SUM(quarantine_qty) FILTER (WHERE batch_number = ?), 0) AS quarantine
		FROM product_batches WHERE warehouse_id = ? AND product_id = ? AND deleted_at IS NULL AND current_qty > 0`, p.BatchNumber, p.BatchNumber, p.WarehouseID, p.ProductID).Scan(&r).Error; err != nil {
		return "", err
	}
	free, label := r.Chosen, "batch "+p.BatchNumber
	if p.BatchNumber == "" {
		free, label = balanceQty-r.Total, "tanpa batch"
	}
	info := ""
	if p.BatchNumber != "" && p.blocksQuarantine() && r.Quarantine > 0 {
		free -= r.Quarantine
		info = fmt.Sprintf(", dikarantina %g", r.Quarantine)
	}
	if free+0.0001 >= p.Qty {
		return "", nil
	}
	var name string
	tx.Raw("SELECT name FROM products WHERE id = ?", p.ProductID).Scan(&name)
	return fmt.Sprintf("Stok %s %s tidak cukup (sisa %g%s, diperlukan %g)", name, label, max(free, 0), info, p.Qty), nil
}

// quarantineShort: pesan penolakan bila stok di luar karantina tidak cukup.
func quarantineShort(tx *gorm.DB, p StockMutationParams, available float64) (string, error) {
	var q float64
	if err := tx.Model(&models.ProductBatch{}).Where("warehouse_id = ? AND product_id = ? AND current_qty > 0", p.WarehouseID, p.ProductID).
		Select("COALESCE(SUM(LEAST(quarantine_qty, current_qty)), 0)").Scan(&q).Error; err != nil || q <= 0 || available-q+0.0001 >= p.Qty {
		return "", err
	}
	return fmt.Sprintf("stok di luar karantina tidak cukup (stok %g, dikarantina %g, diminta %g)", available, q, p.Qty), nil
}

// LogQuarantine mencatat perubahan karantina satu batch. kind: HOLD (dikarantina), RELEASE (dilepas), OUT (keluar gudang).
func LogQuarantine(tx *gorm.DB, b *models.ProductBatch, kind string, qty float64, reason, notes, docNo string, userID uuid.UUID) error {
	var user string
	if err := tx.Raw("SELECT username FROM users WHERE id = ?", userID).Scan(&user).Error; err != nil {
		return err
	}
	return tx.Create(&models.StockQuarantineLog{CompanyID: b.CompanyID, BranchID: b.BranchID, WarehouseID: b.WarehouseID, ProductID: b.ProductID, BatchID: b.ID,
		BatchNumber: b.BatchNumber, ExpiredDate: b.ExpiredDate, Kind: kind, Qty: qty, BalanceAfter: b.QuarantineQty, Reason: reason, Notes: notes, DocNo: docNo,
		CreatedBy: userID, CreatedByName: user}).Error
}

// MutateStock is a backward-compatible wrapper around MutateStockWithBatches.
func MutateStock(tx *gorm.DB, params StockMutationParams) (*models.StockBalance, error) {
	bal, _, err := MutateStockWithBatches(tx, params)
	return bal, err
}

// cleanBarcodePart menyisakan karakter yang aman untuk Code 128 (tanpa "/", karena dipakai sebagai pemisah).
func cleanBarcodePart(s string) string {
	var b strings.Builder
	for _, r := range strings.ToUpper(strings.TrimSpace(s)) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '.' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// BuildExpiryBarcode menyusun isi barcode expired: YYMMDD + BATCH tanpa pemisah (ED selalu 6 angka di depan),
// bentuk terpendek untuk Code 128 karena angka berurutan dirapatkan dua-dua.
func BuildExpiryBarcode(batchNo string, exp time.Time) string {
	return exp.Format("060102") + cleanBarcodePart(batchNo)
}

// ParseExpiryBarcode membaca label ED: YYMMDDBATCH, atau label lama BATCH/YYMMDD dan KODEITEM/BATCH/YYMMDD.
func ParseExpiryBarcode(label string) (productCode, batch, ed string, ok bool) {
	label = strings.ToUpper(strings.TrimSpace(label))
	switch p := strings.Split(label, "/"); len(p) {
	case 1:
		if len(label) <= 6 {
			return "", "", "", false
		}
		ed, batch = label[:6], label[6:]
	case 2:
		batch, ed = p[0], p[1]
	case 3:
		productCode, batch, ed = p[0], p[1], p[2]
	default:
		return "", "", "", false
	}
	_, err := time.Parse("060102", ed)
	return productCode, batch, ed, err == nil && batch != ""
}

// MatchExpiryBarcode: apakah label hasil scan milik batch ini. Semua bentuk label lama yang sudah tertempel
// di barang tetap diterima.
func MatchExpiryBarcode(label, stored, productCode, batchNo string, exp time.Time) bool {
	label = strings.ToUpper(strings.TrimSpace(label))
	if label == "" {
		return false
	}
	if strings.EqualFold(strings.TrimSpace(stored), label) {
		return true
	}
	code, batch, ed, ok := ParseExpiryBarcode(label)
	if !ok || (code != "" && code != cleanBarcodePart(productCode)) {
		return false
	}
	if batch == cleanBarcodePart(batchNo) && ed == exp.Format("060102") {
		return true
	}
	// ED tersimpan di barcode bisa berbeda dari ED batch (batch yang sama diterima lagi), jadi ikut dicek
	_, sBatch, sEd, sOk := ParseExpiryBarcode(stored)
	return sOk && batch == sBatch && ed == sEd
}

// AssignExpiryBarcode membuat barcode expired untuk batch item di gudang dan menyimpannya di ProductBatch.
// Mengembalikan "" bila batch / expired date belum diisi.
func AssignExpiryBarcode(tx *gorm.DB, warehouseID, productID uuid.UUID, batchNo string, exp *time.Time) string {
	batchNo = strings.TrimSpace(batchNo)
	if exp == nil || exp.IsZero() || batchNo == "" || strings.EqualFold(batchNo, "DEFAULT") {
		return ""
	}
	code := BuildExpiryBarcode(batchNo, *exp)
	tx.Model(&models.ProductBatch{}).
		Where("warehouse_id = ? AND product_id = ? AND batch_number = ?", warehouseID, productID, batchNo).
		Update("expiry_barcode", code)
	return code
}
