package services

import (
	"fmt"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// OpnameFreezeCheck: obat yang sedang ada di lembar stock opname berstatus pembekuan (DRAFT atau
// menunggu persetujuan) tidak boleh bergerak di gudang itu, supaya hitungan fisik tetap sama dengan
// stok sistem sampai selisih dibukukan. Pembukuan opname sendiri (DocType OPNAME) dikecualikan.
// Unit Apotek tidak pernah dibekukan: penjualan tetap jalan selama opname.
func OpnameFreezeCheck(tx *gorm.DB, warehouseID, productID uuid.UUID, docType string) error {
	if docType == "OPNAME" {
		return nil
	}
	var no string
	err := tx.Raw(`SELECT o.opname_no FROM stock_opnames o JOIN stock_opname_items i ON i.opname_id = o.id AND i.deleted_at IS NULL
		WHERE o.deleted_at IS NULL AND o.freeze_stock
			AND NOT EXISTS (SELECT 1 FROM companies co WHERE co.id = o.company_id AND UPPER(co.business_type) = 'APOTEK') AND o.warehouse_id = ? AND i.product_id = ? AND o.status IN ('DRAFT', 'MENUNGGU_PERSETUJUAN')
		LIMIT 1`, warehouseID, productID).Scan(&no).Error
	if err != nil {
		return err
	}
	if no != "" {
		return fmt.Errorf("obat ini sedang dalam stock opname %s (stok dibekukan). Selesaikan atau batalkan opname dulu", no)
	}
	return nil
}
