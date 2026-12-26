package handlers

import (
	"testing"

	"github.com/google/uuid"

	"farmasi/backend/models"
)

func TestFillApproveItems_RequestTanpaItemDianggapDiterimaPenuh(t *testing.T) {
	a := models.SalesReturnItem{Qty: 3, BatchNumber: "112233", Condition: "BAIK"}
	a.ID = uuid.New()
	got := fillApproveItems([]models.SalesReturnItem{a}, nil)
	if len(got) != 1 {
		t.Fatalf("harus 1 item, dapat %d", len(got))
	}
	if got[0].ID != a.ID || got[0].AcceptedQty != 3 || got[0].RejectedQty != 0 || got[0].BatchNumber != "112233" || got[0].Condition != "BAIK" {
		t.Fatalf("item default salah: %+v", got[0])
	}
}

func TestFillApproveItems_ItemDariRequestTidakDitimpa(t *testing.T) {
	a := models.SalesReturnItem{Qty: 5, Condition: "BAIK"}
	a.ID = uuid.New()
	b := models.SalesReturnItem{Qty: 2, Condition: "BAIK"}
	b.ID = uuid.New()
	given := []adminApproveItem{{ID: a.ID, Condition: "RUSAK", AcceptedQty: 1, RejectedQty: 4}}
	got := fillApproveItems([]models.SalesReturnItem{a, b}, given)
	if len(got) != 2 {
		t.Fatalf("harus 2 item, dapat %d", len(got))
	}
	if got[0].Condition != "RUSAK" || got[0].AcceptedQty != 1 || got[0].RejectedQty != 4 {
		t.Fatalf("pilihan petugas tidak boleh ditimpa: %+v", got[0])
	}
	if got[1].ID != b.ID || got[1].AcceptedQty != 2 {
		t.Fatalf("item yang tidak disebut harus diterima penuh: %+v", got[1])
	}
}
