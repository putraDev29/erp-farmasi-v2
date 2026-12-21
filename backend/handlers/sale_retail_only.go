package handlers

import (
	"fmt"
	"net/http"
	"strings"

	"farmasi/backend/database"

	"github.com/google/uuid"
)

// Menu Kasir hanya melayani penjualan eceran: satuan terkecil (satuan dasar) obat.
// Penjualan Box / kemasan besar dilakukan lewat Faktur / Sales Order. Dijaga di server,
// bukan hanya di layar, supaya tidak bisa dilewati dengan memanggil API langsung.
func kasirRetailOnly(channel string, items []CheckoutItem) (int, string) {
	if !strings.EqualFold(strings.TrimSpace(channel), "KASIR") || len(items) == 0 {
		return 0, ""
	}
	ids := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		ids = append(ids, it.ProductID)
	}
	var rows []struct {
		ID         uuid.UUID
		Name       string
		BaseUnitID *uuid.UUID
		BaseName   string
	}
	if err := database.DB.Raw(`SELECT p.id, p.name, p.base_unit_id, COALESCE(u.name, '') AS base_name
		FROM products p LEFT JOIN units u ON u.id = p.base_unit_id WHERE p.id IN ?`, ids).Scan(&rows).Error; err != nil {
		return http.StatusInternalServerError, "Gagal memeriksa satuan penjualan kasir"
	}
	base := map[uuid.UUID]struct {
		name, unit string
		id         *uuid.UUID
	}{}
	for _, r := range rows {
		base[r.ID] = struct {
			name, unit string
			id         *uuid.UUID
		}{r.Name, r.BaseName, r.BaseUnitID}
	}
	for _, it := range items {
		b, ok := base[it.ProductID]
		if !ok || b.id == nil {
			continue
		}
		if *b.id != it.UnitID {
			return http.StatusBadRequest, fmt.Sprintf("Kasir hanya melayani penjualan eceran (satuan %s). %s tidak bisa dijual dalam satuan kemasan besar di Kasir; gunakan menu Faktur Penjualan.", b.unit, b.name)
		}
	}
	return 0, ""
}
