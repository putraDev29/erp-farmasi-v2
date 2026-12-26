package handlers

// Jejak perubahan rak yang dilakukan manual dari master item (web): ubah rak / lokasi / isi rak, buka kemasan,
// dan rak di formulir item. Masuk ke log perpindahan rak yang sama dengan tugas rak, supaya tidak ada jalur tanpa jejak.

import (
	"fmt"
	"math"
	"strings"

	"farmasi/backend/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func writeRackLog(tx *gorm.DB, c *gin.Context, e models.RackMovementLog) error {
	e.CompanyID = c.MustGet("company_id").(uuid.UUID)
	e.UserID = c.MustGet("user_id").(uuid.UUID)
	e.UserName = ffUserName(e.UserID)
	return tx.Create(&e).Error
}

// logRackEdits membandingkan keadaan rak sebelum dan sesudah simpan dari master item; satu baris log per satuan yang berubah.
func logRackEdits(tx *gorm.DB, c *gin.Context, p models.Product, warehouseID uuid.UUID, before []rackUnit, after []rackUnit) error {
	old := map[uuid.UUID]rackUnit{}
	for _, u := range before {
		old[u.UnitID] = u
	}
	for _, n := range after {
		o := old[n.UnitID]
		var notes []string
		if o.Rack != n.Rack {
			notes = append(notes, fmt.Sprintf("rak \"%s\" → \"%s\"", o.Rack, n.Rack))
		}
		if o.StorageLocation != n.StorageLocation {
			notes = append(notes, fmt.Sprintf("lokasi \"%s\" → \"%s\"", o.StorageLocation, n.StorageLocation))
		}
		if math.Abs(o.Qty-n.Qty) > 0.00001 {
			notes = append(notes, fmt.Sprintf("isi rak %g → %g %s", o.Qty, n.Qty, n.UnitName))
		}
		if len(notes) == 0 {
			continue
		}
		note := "Diubah dari master item: " + strings.Join(notes, "; ")
		if err := writeRackLog(tx, c, models.RackMovementLog{
			WarehouseID: warehouseID, ProductID: p.ID, Type: "UBAH_RAK", FromUnitID: n.UnitID, ToUnitID: n.UnitID,
			FromQty: o.Qty, ToQty: n.Qty, RackName: n.Rack, Note: note,
		}); err != nil {
			return err
		}
	}
	return nil
}
