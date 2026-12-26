package handlers

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// Periksa & Terima: faktur langsung berstatus Verifikasi Gudang, terkunci, dan belum boleh disetujui Admin.
func TestStartReceiveLocksPurchase(t *testing.T) {
	dsn := os.Getenv("TEST_DSN")
	if !strings.Contains(dsn, "uji") {
		t.Skip("butuh salinan database")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Error)})
	if err != nil {
		t.Fatal(err)
	}
	database.DB = db
	if err := database.MigrateDB(db); err != nil {
		t.Fatal(err)
	}
	gin.SetMode(gin.TestMode)
	var wh models.Warehouse
	db.Order("created_at").First(&wh)
	var br models.Branch
	db.First(&br, "id = ?", wh.BranchID)
	var user models.User
	db.Where("company_id = ? AND is_active", br.CompanyID).First(&user)
	sfx := uuid.NewString()[:6]
	sup := models.Supplier{CompanyID: br.CompanyID, Code: "SUP" + sfx, Name: "SUPPLIER " + sfx}
	if err := db.Create(&sup).Error; err != nil {
		t.Fatal(err)
	}
	pu := models.Purchase{CompanyID: br.CompanyID, BranchID: br.ID, WarehouseID: wh.ID, SupplierID: sup.ID, InvoiceNo: "UJI-SR-" + sfx, CreatedBy: user.ID,
		Date: time.Now(), DueDate: time.Now(), Status: "DRAFT", VerificationStatus: "MENUNGGU_PENERIMAAN", PBFInvoiceNo: "PBF-" + sfx}
	if err := db.Create(&pu).Error; err != nil {
		t.Fatal(err)
	}

	call := func(h gin.HandlerFunc, method, body string, gudang bool) (int, string) {
		w := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(w)
		c.Request = httptest.NewRequest(method, "/x", bytes.NewBufferString(body))
		c.Request.Header.Set("Content-Type", "application/json")
		c.Params = gin.Params{{Key: "id", Value: pu.ID.String()}}
		c.Set("company_id", br.CompanyID)
		c.Set("branch_id", br.ID)
		c.Set("user_id", user.ID)
		if gudang {
			c.Set("username", "gudang")
			c.Set("roles", []string{"Gudang"})
		} else {
			c.Set("username", "admin")
			c.Set("roles", []string{"Admin"})
		}
		h(c)
		return w.Code, w.Body.String()
	}
	h := &PurchaseHandler{}
	status := func() (string, *time.Time) {
		var cur models.Purchase
		db.First(&cur, "id = ?", pu.ID)
		return cur.VerificationStatus, cur.WarehouseVerifiedAt
	}

	if code, _ := call(h.StartReceivePurchase, http.MethodPost, "{}", false); code != http.StatusForbidden {
		t.Fatalf("non-gudang harus 403, dapat %d", code)
	}
	if code, body := call(h.StartReceivePurchase, http.MethodPost, "{}", true); code != http.StatusOK {
		t.Fatalf("start-receive harus 200, dapat %d %s", code, body)
	}
	if st, ver := status(); st != "VERIFIKASI_GUDANG" || ver != nil {
		t.Fatalf("harus VERIFIKASI_GUDANG dengan verified_at kosong, dapat %s %v", st, ver)
	}
	// diulang tidak menggandakan apa pun
	if code, _ := call(h.StartReceivePurchase, http.MethodPost, "{}", true); code != http.StatusOK {
		t.Fatalf("start-receive kedua harus tetap 200, dapat %d", code)
	}
	// Admin: tidak bisa edit, tidak bisa hapus, tidak bisa menyetujui sebelum gudang selesai
	if code, body := call(h.UpdatePurchase, http.MethodPut, `{"notes":"coba ubah"}`, false); code != http.StatusBadRequest || !strings.Contains(body, "dikunci") {
		t.Fatalf("edit harus ditolak (dikunci), dapat %d %s", code, body)
	}
	if code, body := call(h.DeletePurchase, http.MethodDelete, "", false); code != http.StatusBadRequest || !strings.Contains(body, "dikunci") {
		t.Fatalf("hapus harus ditolak (dikunci), dapat %d %s", code, body)
	}
	if code, body := call(h.AdminApprovePurchase, http.MethodPut, "{}", false); code != http.StatusBadRequest || !strings.Contains(body, "Petugas Gudang") {
		t.Fatalf("persetujuan sebelum gudang selesai harus ditolak, dapat %d %s", code, body)
	}
	if code, body := call(h.VerifyPurchase, http.MethodPut, `{"is_verified":true}`, false); code != http.StatusBadRequest {
		t.Fatalf("verifikasi Admin sebelum gudang selesai harus ditolak, dapat %d %s", code, body)
	}
	if st, _ := status(); st != "VERIFIKASI_GUDANG" {
		t.Fatalf("status tidak boleh berubah, dapat %s", st)
	}
	// Gudang menekan Verifikasi â†’ selesai, verified_at terisi
	if code, body := call(h.ReceivePurchaseInvoice, http.MethodPost, `{"items":[]}`, true); code != http.StatusOK {
		t.Fatalf("verifikasi gudang harus 200, dapat %d %s", code, body)
	}
	if st, ver := status(); st != "VERIFIKASI_GUDANG" || ver == nil {
		t.Fatalf("setelah verifikasi, verified_at harus terisi, dapat %s %v", st, ver)
	}
	// masih terkunci untuk edit/hapus
	if code, _ := call(h.DeletePurchase, http.MethodDelete, "", false); code != http.StatusBadRequest {
		t.Fatalf("hapus tetap ditolak, dapat %d", code)
	}
}
