package handlers

import (
	"fmt"
	"math"
	"net/http"
	"strconv"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

type ctItem struct {
	ID        uuid.UUID `json:"id"`
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Unit      string    `json:"unit"`
	Batch     string    `json:"batch"`
	Qty       float64   `json:"qty"`
	Price     float64   `json:"price"`
	Discount  float64   `json:"discount"`
	NotaShare float64   `json:"nota_share"`
	DPP       float64   `json:"dpp"`
	PPN       float64   `json:"ppn"`
	POPrice   *float64  `json:"po_price"`
	POQty     *float64  `json:"po_qty"`
	Result    string    `json:"result"` // SESUAI, DICEK, TIDAK_PASTI
	Notes     []string  `json:"notes"`
}

// GetCoretaxItems GET /purchases/coretax/items?purchase_id=&doc_id=
// File Coretax hanya memuat total per faktur, jadi barang dicek lewat dua hal:
// jumlah DPP semua barang dibanding Coretax, lalu harga & qty tiap barang dibanding PO.
func (h *PurchaseHandler) GetCoretaxItems(c *gin.Context) {
	companyID := c.MustGet("company_id").(uuid.UUID)
	pid, err := uuid.Parse(c.Query("purchase_id"))
	if err != nil {
		utils.SendError(c, http.StatusBadRequest, "Pembelian tidak valid", nil)
		return
	}
	var p models.Purchase
	if err := database.DB.Preload("Items.Product").Preload("Items.Unit").Preload("PurchaseOrder").
		First(&p, "id = ? AND company_id = ? AND branch_id IN ?", pid, companyID, viewBranchIDs(c)).Error; err != nil {
		utils.SendError(c, http.StatusNotFound, "Pembelian tidak ditemukan di cabang ini", nil)
		return
	}
	var doc *models.CoretaxInputInvoice
	if id, err := uuid.Parse(c.Query("doc_id")); err == nil {
		var d models.CoretaxInputInvoice
		if database.DB.First(&d, "id = ? AND company_id = ?", id, companyID).Error == nil {
			doc = &d
		}
	}
	var poItems []models.PurchaseOrderItem
	poNo := ""
	if p.PurchaseOrderID != nil {
		database.DB.Where("purchase_order_id = ?", *p.PurchaseOrderID).Find(&poItems)
		if p.PurchaseOrder != nil {
			poNo = p.PurchaseOrder.OrderNo
		}
	}
	items, hints, sum := checkCoretaxItems(&p, poItems, doc)
	utils.SendSuccess(c, "Rincian barang", gin.H{"items": items, "hints": hints, "sum_dpp": sum, "po_no": poNo})
}

// checkCoretaxItems memberi status tiap barang dan dugaan penyebab bila total berbeda.
func checkCoretaxItems(p *models.Purchase, poItems []models.PurchaseOrderItem, doc *models.CoretaxInputInvoice) ([]ctItem, []string, float64) {
	items := []ctItem{}
	hints := []string{}
	lineNet := func(it models.PurchaseItem) float64 { return math.Max(0, it.Qty*it.UnitPrice-it.Discount) }
	sumNet := 0.0
	for _, it := range p.Items {
		sumNet += lineNet(it)
	}
	notaDisc := math.Min(p.Discount, sumNet)
	dppTotal := sumNet - notaDisc
	diff, dppOff, ppnOff := 0.0, false, false
	if doc != nil {
		diff = dppTotal - doc.SalePrice
		dppOff, ppnOff = !near(dppTotal, doc.SalePrice), !near(p.TaxAmount, doc.VAT)
	}

	for _, it := range p.Items {
		net := lineNet(it)
		x := ctItem{ID: it.ID, Batch: it.BatchNumber, Qty: it.Qty, Price: it.UnitPrice, Discount: it.Discount, Notes: []string{}}
		if it.Product != nil {
			x.Code, x.Name = it.Product.Code, it.Product.Name
		}
		if it.Unit != nil {
			x.Unit = it.Unit.Name
		}
		if sumNet > 0 {
			x.NotaShare = notaDisc * net / sumNet
		}
		x.DPP = net - x.NotaShare
		if dppTotal > 0 {
			x.PPN = p.TaxAmount * x.DPP / dppTotal
		}
		suspect := false
		warn := func(s string) {
			x.Notes = append(x.Notes, s)
			suspect = true
		}

		if p.PurchaseOrderID != nil {
			var po *models.PurchaseOrderItem
			for i := range poItems {
				if poItems[i].ProductID == it.ProductID && (po == nil || (poItems[i].UnitID == it.UnitID && po.UnitID != it.UnitID)) {
					po = &poItems[i]
				}
			}
			switch {
			case po == nil:
				warn("Tidak ada di PO")
			case po.UnitID != it.UnitID:
				x.Notes = append(x.Notes, "Satuan berbeda dari PO")
			default:
				price, qty := po.UnitPrice, po.Qty
				x.POPrice, x.POQty = &price, &qty
				if math.Abs(price-it.UnitPrice) > 1 {
					warn("Harga di PO Rp " + idThousand(price))
				}
				if it.Qty > qty+0.0001 {
					warn("Qty melebihi PO (" + strconv.FormatFloat(qty, 'f', -1, 64) + ")")
				}
			}
		}
		if dppOff {
			units := 0.0
			if it.UnitPrice > coretaxTolerance {
				units = math.Round(math.Abs(diff) / it.UnitPrice)
			}
			switch {
			case len(p.Items) > 1 && x.DPP > coretaxTolerance && near(diff, x.DPP):
				warn("Nilainya sama dengan selisih: mungkin barang ini tidak ada di faktur pajak")
			case it.Discount > coretaxTolerance && near(math.Abs(diff), it.Discount):
				warn("Potongannya sama dengan selisih")
			case units >= 1 && units <= it.Qty && near(units*it.UnitPrice, math.Abs(diff)):
				warn(fmt.Sprintf("Selisihnya setara %.0f %s barang ini, cek qty", units, x.Unit))
			}
		}
		switch {
		case suspect:
			x.Result = "DICEK"
		case doc != nil && !dppOff && !ppnOff:
			x.Result = "SESUAI"
		default:
			x.Result = "TIDAK_PASTI"
		}
		items = append(items, x)
	}

	if !near(sumNet, p.Subtotal) {
		hints = append(hints, "Jumlah nilai barang tidak sama dengan subtotal pembelian. Cek lagi input barangnya")
	}
	if dppOff {
		if p.Discount > coretaxTolerance && near(-diff, p.Discount) {
			hints = append(hints, "Selisihnya sama dengan potongan nota: potongan itu tidak ada di faktur pajak")
		}
		if p.ShippingFee > coretaxTolerance && near(-diff, p.ShippingFee) {
			hints = append(hints, "Selisihnya sama dengan ongkos kirim: ongkir ikut dihitung di faktur pajak")
		}
		if near(dppTotal, doc.SalePrice+doc.VAT) {
			hints = append(hints, "Harga di ERP tampaknya sudah termasuk PPN, seharusnya harga sebelum PPN")
		}
	} else if ppnOff {
		hints = append(hints, fmt.Sprintf("DPP sudah sama, yang berbeda hanya PPN. Cek persen PPN di pembelian (sekarang %s%%)", strconv.FormatFloat(p.TaxPercent, 'f', -1, 64)))
	}
	return items, hints, dppTotal
}
