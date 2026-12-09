package handlers

import (
	"testing"

	"farmasi/backend/models"

	"github.com/google/uuid"
)

func TestDiffSaleItems(t *testing.T) {
	u := uuid.New()
	same, qty, price, gone, added := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	it := func(p uuid.UUID, q, pr, d float64) models.SaleItem {
		return models.SaleItem{ProductID: p, UnitID: u, Qty: q, UnitPrice: pr, Discount: d}
	}
	got := diffSaleItems(
		[]models.SaleItem{it(same, 2, 100, 0), it(same, 3, 100, 0), it(qty, 10, 50, 0), it(price, 1, 100, 0), it(gone, 4, 10, 0)},
		[]models.SaleItem{it(same, 5, 100, 0), it(qty, 8, 50, 0), it(price, 1, 100, 10), it(added, 6, 10, 0)},
	)
	if len(got) != 4 {
		t.Fatalf("harus 4 perubahan, dapat %d: %+v", len(got), got)
	}
	if got[0].ProductID != qty || got[0].OldQty != 10 || got[0].NewQty != 8 || got[0].OldNet != got[0].NewNet {
		t.Errorf("qty salah: %+v", got[0])
	}
	if got[1].ProductID != price || got[1].OldNet != 100 || got[1].NewNet != 90 {
		t.Errorf("harga salah: %+v", got[1])
	}
	if got[2].ProductID != gone || got[2].NewQty != 0 {
		t.Errorf("hapus salah: %+v", got[2])
	}
	if got[3].ProductID != added || got[3].OldQty != 0 {
		t.Errorf("tambah salah: %+v", got[3])
	}
}
