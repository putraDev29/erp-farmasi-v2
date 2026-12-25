package handlers

import (
	"fmt"
	"math"
	"net/http"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// Proses Jadi (hasil perakitan) membukukan:
//   - bahan baku komponen BOM dipotong dari stok gudang (FEFO per batch),
//   - barang jadi masuk stok dengan HPP = (biaya bahan + tenaga kerja + overhead) / jumlah jadi,
//   - jurnal: Persediaan (barang jadi) Dr, Persediaan (bahan) Cr, Alokasi Tenaga Kerja Cr, Alokasi Overhead Cr.
//
// Pembatalan (hapus) membalik semuanya: stok bahan kembali ke batch asalnya, barang jadi dikeluarkan, jurnal dibalik.

const assemblyFinDoc = "ASSEMBLY_FIN"

// resolveAssemblyBOM memilih formula: BOM pada pesanan perakitan bila ada, jika tidak BOM aktif terbaru untuk produk jadi.
func resolveAssemblyBOM(tx *gorm.DB, companyID, productID uuid.UUID, ap *models.AssemblyProcess) (*models.BillOfMaterial, error) {
	var bomID *uuid.UUID
	if ap != nil && ap.AssemblyOrderID != nil {
		var order models.AssemblyOrder
		if err := tx.Select("id", "bom_id").First(&order, "id = ?", *ap.AssemblyOrderID).Error; err == nil {
			bomID = order.BOMID
		}
	}
	q := tx.Preload("Items.Product").Where("company_id = ?", companyID)
	if bomID != nil && *bomID != uuid.Nil {
		q = q.Where("id = ?", *bomID)
	} else {
		q = q.Where("product_id = ? AND is_active = ?", productID, true).Order("created_at DESC")
	}
	var bom models.BillOfMaterial
	if err := q.First(&bom).Error; err != nil {
		return nil, docErr("Belum ada formula BOM aktif untuk barang jadi ini. Buat dulu di menu Resep Perakitan (BOM).")
	}
	if bom.ProductID != productID {
		return nil, docErr("Barang jadi tidak sesuai dengan formula BOM pada pesanan perakitan")
	}
	if len(bom.Items) == 0 {
		return nil, docErr("Formula BOM " + bom.Code + " belum punya bahan baku komponen")
	}
	return &bom, nil
}

func (h *AssemblyHandler) CreateAssemblyFinished(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	userName := c.GetString("username")
	if userName == "" {
		userName = "-"
	}

	var req struct {
		WarehouseID       uuid.UUID  `json:"warehouse_id" binding:"required"`
		AssemblyProcessID *uuid.UUID `json:"assembly_process_id"`
		CustomerCode      string     `json:"customer_code"`
		CustomerName      string     `json:"customer_name"`
		ProductID         *uuid.UUID `json:"product_id"`
		ProductName       string     `json:"product_name"`
		TotalProcess      float64    `json:"total_process"`
		Date              *string    `json:"date"`
		Notes             string     `json:"notes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data proses jadi tidak valid", err.Error())
		return
	}
	if req.TotalProcess <= 0 {
		req.TotalProcess = 1
	}

	var finished models.AssemblyFinished
	ok := stockTx(c, func(tx *gorm.DB) error {
		wh, err := companyWarehouse(tx, companyID, req.WarehouseID)
		if err != nil {
			return err
		}
		finishedNo, err := services.GenerateDocNumber(tx, companyID, "PJ")
		if err != nil {
			return err
		}

		txnDate := docDate(req.Date)
		custCode, custName := req.CustomerCode, req.CustomerName
		prodID, prodName := req.ProductID, req.ProductName

		var ap *models.AssemblyProcess
		if req.AssemblyProcessID != nil && *req.AssemblyProcessID != uuid.Nil {
			var found models.AssemblyProcess
			if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND company_id = ?", *req.AssemblyProcessID, companyID).First(&found).Error; err != nil {
				return docErr("Proses perakitan tidak ditemukan")
			}
			ap = &found
			if custCode == "" {
				custCode = ap.CustomerCode
			}
			if custName == "" {
				custName = ap.CustomerName
			}
			if prodID == nil || *prodID == uuid.Nil {
				prodID = ap.ProductID
			}
			if prodName == "" {
				prodName = ap.ProductName
			}
			if ap.FinishedQty+req.TotalProcess > ap.ProcessQty+0.0001 {
				return docErr(fmt.Sprintf("Jumlah jadi melebihi jumlah proses (proses %.2f, sudah jadi %.2f)", ap.ProcessQty, ap.FinishedQty))
			}
		}

		finished = models.AssemblyFinished{
			CompanyID: companyID, BranchID: wh.BranchID, WarehouseID: wh.ID, AssemblyProcessID: req.AssemblyProcessID,
			FinishedNo: finishedNo, Date: txnDate, CustomerCode: custCode, CustomerName: custName,
			ProductID: prodID, ProductName: prodName, TotalProcess: req.TotalProcess, Notes: req.Notes,
			Status: "COMPLETED", CreatedBy: userID, CreatedByName: userName,
		}

		var bom *models.BillOfMaterial
		var used []models.AssemblyFinishedItem
		if prodID != nil && *prodID != uuid.Nil {
			bom, err = resolveAssemblyBOM(tx, companyID, *prodID, ap)
			if err != nil {
				return err
			}
			finished.BOMID = &bom.ID
			yield := bom.YieldQty
			if yield <= 0 {
				yield = 1
			}
			runs := req.TotalProcess / yield

			// 1) Potong bahan baku (FEFO) dan kumpulkan nilainya.
			var earliest *time.Time
			for _, bi := range bom.Items {
				need := bi.Qty * runs * (1 + bi.ScrapRate/100)
				if need <= 0 {
					continue
				}
				unit := bi.UnitID
				name := bi.ProductID.String()
				code := ""
				if bi.Product != nil {
					name, code = bi.Product.Name, bi.Product.Code
				}
				batches, err := moveStock(tx, services.StockMutationParams{CompanyID: companyID, BranchID: wh.BranchID, WarehouseID: wh.ID,
					ProductID: bi.ProductID, UnitID: &unit, DocType: "ASSEMBLY_USE", DocNo: finishedNo, MovementType: "OUT", Qty: need,
					RespectHold: true, CreatedBy: userID, Notes: "Bahan baku perakitan " + finishedNo})
				if err != nil {
					return docErr("Bahan baku " + name + ": " + err.Error())
				}
				for _, b := range batches {
					row := models.AssemblyFinishedItem{ProductID: bi.ProductID, ProductCode: code, ProductName: name, UnitID: &unit,
						Qty: b.Qty, UnitCost: b.CostPrice}
					if !b.Unbatched {
						row.BatchNumber, row.ExpiredDate = b.BatchNumber, b.ExpiredDate
						if b.ExpiredDate != nil && (earliest == nil || b.ExpiredDate.Before(*earliest)) {
							d := *b.ExpiredDate
							earliest = &d
						}
					}
					used = append(used, row)
					finished.MaterialCost += b.Qty * b.CostPrice
				}
			}
			finished.MaterialCost = round2(finished.MaterialCost)
			finished.LaborCost = round2(bom.LaborCost * runs)
			finished.OverheadCost = round2(bom.OverheadCost * runs)
			finished.TotalCost = round2(finished.MaterialCost + finished.LaborCost + finished.OverheadCost)
			finished.UnitCost = math.Round(finished.TotalCost/req.TotalProcess*10000) / 10000
			if earliest != nil {
				finished.BatchNumber, finished.ExpiredDate = finishedNo, earliest
			}
		}

		if err := tx.Create(&finished).Error; err != nil {
			return err
		}
		for i := range used {
			used[i].AssemblyFinishedID = finished.ID
		}
		if len(used) > 0 {
			if err := tx.Create(&used).Error; err != nil {
				return err
			}
		}

		if bom != nil {
			// 2) Barang jadi masuk stok dengan HPP hasil costing.
			unit := bom.UnitID
			if _, err := moveStock(tx, services.StockMutationParams{CompanyID: companyID, BranchID: wh.BranchID, WarehouseID: wh.ID,
				ProductID: *prodID, UnitID: &unit, DocType: assemblyFinDoc, DocNo: finishedNo, MovementType: "IN", Qty: req.TotalProcess,
				UnitCost: finished.UnitCost, BatchNumber: finished.BatchNumber, ExpiredDate: finished.ExpiredDate, ExactBatch: true,
				Notes: "Barang Jadi Hasil Perakitan: " + finishedNo, CreatedBy: userID}); err != nil {
				return err
			}

			// 3) Jurnal.
			if finished.TotalCost > 0 {
				inv := services.InventoryAccountCode(tx, companyID)
				entries := []services.JournalEntryParam{
					{AccountCode: inv, Debit: finished.TotalCost, Description: "Barang jadi perakitan " + finishedNo},
					{AccountCode: inv, Credit: finished.MaterialCost, Description: "Bahan baku terpakai " + finishedNo},
				}
				if finished.LaborCost > 0 {
					entries = append(entries, services.JournalEntryParam{AccountCode: assemblyLaborAccount(tx, companyID), Credit: finished.LaborCost, Description: "Alokasi tenaga kerja " + finishedNo})
				}
				if finished.OverheadCost > 0 {
					entries = append(entries, services.JournalEntryParam{AccountCode: assemblyOverheadAccount(tx, companyID), Credit: finished.OverheadCost, Description: "Alokasi overhead " + finishedNo})
				}
				if _, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{CompanyID: companyID, BranchID: wh.BranchID, Date: txnDate,
					RefType: assemblyFinDoc, RefNo: finishedNo, Description: "Jurnal Proses Jadi Perakitan " + finishedNo, CreatedBy: userID, Entries: entries}); err != nil {
					return err
				}
			}
		}

		if ap != nil {
			ap.FinishedQty += req.TotalProcess
			if ap.FinishedQty >= ap.ProcessQty-0.0001 {
				ap.Status = "COMPLETED"
			}
			if err := tx.Save(ap).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if ok {
		utils.SendCreated(c, "Proses jadi berhasil dibuat, stok bahan baku dipotong dan barang jadi dibukukan", finished)
	}
}

func assemblyLaborAccount(tx *gorm.DB, companyID uuid.UUID) string {
	return services.ResolveSettingAccountCode(tx, companyID, "assembly_labor_absorbed", "6-4100", "Alokasi Tenaga Kerja Perakitan", "EXPENSE", "OPERATING_EXPENSE", "CREDIT")
}

func assemblyOverheadAccount(tx *gorm.DB, companyID uuid.UUID) string {
	return services.ResolveSettingAccountCode(tx, companyID, "assembly_overhead_absorbed", "6-4200", "Alokasi Overhead Perakitan", "EXPENSE", "OPERATING_EXPENSE", "CREDIT")
}

// UpdateAssemblyFinished hanya mengubah data keterangan. Jumlah & status tidak boleh diubah karena sudah
// membukukan stok dan jurnal; untuk koreksi, hapus (batalkan) lalu buat ulang.
func (h *AssemblyHandler) UpdateAssemblyFinished(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	userName := c.GetString("username")
	if userName == "" {
		userName = "-"
	}
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	var finished models.AssemblyFinished
	if err := database.DB.Where("id = ? AND company_id = ?", id, companyID).First(&finished).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Proses jadi tidak ditemukan", nil)
		return
	}
	var req struct {
		CustomerCode *string  `json:"customer_code"`
		CustomerName *string  `json:"customer_name"`
		ProductName  *string  `json:"product_name"`
		TotalProcess *float64 `json:"total_process"`
		Notes        *string  `json:"notes"`
		Status       *string  `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tidak valid", err.Error())
		return
	}
	if req.TotalProcess != nil && math.Abs(*req.TotalProcess-finished.TotalProcess) > 0.0001 {
		utils.SendError(c, http.StatusBadRequest, "Jumlah proses jadi tidak dapat diubah karena stok & jurnal sudah dibukukan. Hapus lalu buat ulang bila perlu koreksi.", nil)
		return
	}
	if req.Status != nil && *req.Status != finished.Status {
		utils.SendError(c, http.StatusBadRequest, "Status proses jadi tidak dapat diubah manual", nil)
		return
	}
	if req.CustomerCode != nil {
		finished.CustomerCode = *req.CustomerCode
	}
	if req.CustomerName != nil {
		finished.CustomerName = *req.CustomerName
	}
	if req.ProductName != nil {
		finished.ProductName = *req.ProductName
	}
	if req.Notes != nil {
		finished.Notes = *req.Notes
	}
	finished.UpdatedBy = &userID
	finished.UpdatedByName = userName
	if err := database.DB.Save(&finished).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal mengupdate proses jadi", err.Error())
		return
	}
	utils.SendSuccess(c, "Proses jadi berhasil diperbarui", finished)
}

// DeleteAssemblyFinished membatalkan Proses Jadi: barang jadi dikeluarkan dari stok, bahan baku kembali ke batch asalnya,
// jurnal dibalik, lalu dokumen dihapus. Gagal bila barang jadi sudah terpakai (stok tidak cukup).
func (h *AssemblyHandler) DeleteAssemblyFinished(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	userID := c.MustGet("user_id").(uuid.UUID)
	id, err := uuid.Parse(c.Param("id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "ID tidak valid", nil)
		return
	}
	reason := strings.TrimSpace(c.Query("reason"))
	if reason == "" {
		reason = "Dihapus dari menu Proses Jadi"
	}
	if len([]rune(reason)) > 200 {
		reason = string([]rune(reason)[:200])
	}

	var finished models.AssemblyFinished
	ok := stockTx(c, func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("id = ? AND company_id = ?", id, companyID).First(&finished).Error; err != nil {
			return err
		}
		// Dokumen lama (sebelum costing) tidak punya rincian bahan: hanya barang jadi yang bisa dibalik.
		var items []models.AssemblyFinishedItem
		if err := tx.Where("assembly_finished_id = ?", finished.ID).Order("created_at").Find(&items).Error; err != nil {
			return err
		}

		if finished.ProductID != nil && *finished.ProductID != uuid.Nil {
			var unitID *uuid.UUID
			if finished.BOMID != nil {
				var bom models.BillOfMaterial
				if err := tx.Select("id", "unit_id").First(&bom, "id = ?", *finished.BOMID).Error; err == nil {
					u := bom.UnitID
					unitID = &u
				}
			}
			if _, err := moveStock(tx, services.StockMutationParams{CompanyID: companyID, BranchID: finished.BranchID, WarehouseID: finished.WarehouseID,
				ProductID: *finished.ProductID, UnitID: unitID, DocType: assemblyFinDoc + "_VOID", DocNo: finished.FinishedNo, MovementType: "OUT",
				Qty: finished.TotalProcess, UnitCost: finished.UnitCost, BatchNumber: finished.BatchNumber, StrictBatch: finished.BOMID != nil, ReverseAtCost: true,
				Notes: "Pembatalan Proses Jadi " + finished.FinishedNo + ": " + reason, CreatedBy: userID}); err != nil {
				return docErr("Barang jadi tidak dapat ditarik kembali (kemungkinan sudah terpakai/terjual): " + err.Error())
			}
		}
		for _, it := range items {
			if _, err := moveStock(tx, services.StockMutationParams{CompanyID: companyID, BranchID: finished.BranchID, WarehouseID: finished.WarehouseID,
				ProductID: it.ProductID, UnitID: it.UnitID, DocType: "ASSEMBLY_USE_VOID", DocNo: finished.FinishedNo, MovementType: "IN", Qty: it.Qty,
				UnitCost: it.UnitCost, BatchNumber: it.BatchNumber, ExpiredDate: it.ExpiredDate, ExactBatch: true,
				Notes: "Pembatalan Proses Jadi " + finished.FinishedNo + ": " + reason, CreatedBy: userID}); err != nil {
				return err
			}
		}
		if err := reverseJournal(tx, companyID, userID, assemblyFinDoc, finished.FinishedNo, assemblyFinDoc+"_VOID", "Pembatalan Proses Jadi "+finished.FinishedNo); err != nil {
			return err
		}

		if finished.AssemblyProcessID != nil {
			var ap models.AssemblyProcess
			if err := tx.Where("id = ?", *finished.AssemblyProcessID).First(&ap).Error; err == nil {
				ap.FinishedQty = math.Max(0, ap.FinishedQty-finished.TotalProcess)
				if ap.FinishedQty < ap.ProcessQty-0.0001 {
					ap.Status = "IN_PROGRESS"
				}
				if err := tx.Save(&ap).Error; err != nil {
					return err
				}
			}
		}
		now := time.Now()
		if err := tx.Model(&finished).Updates(map[string]interface{}{"status": docCancelled, "cancelled_at": now, "cancel_reason": reason}).Error; err != nil {
			return err
		}
		return tx.Delete(&finished).Error
	})
	if ok {
		utils.SendSuccess(c, "Proses jadi "+finished.FinishedNo+" dibatalkan, stok & jurnal dikembalikan", nil)
	}
}
