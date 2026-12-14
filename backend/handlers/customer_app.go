package handlers

import (
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/services"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Data pelanggan dipakai bersama oleh web (Master Pelanggan) dan aplikasi pelanggan.
// Status verifikasi hanya berubah lewat setCustomerVerification supaya is_verified & customer_status selalu sejalan.

const (
	custVerified = "Terverifikasi"
	custWaiting  = "Menunggu Verifikasi"
	custRejected = "Ditolak"
)

// setCustomerVerification mengubah status verifikasi di memori (belum disimpan).
func setCustomerVerification(cust *models.Customer, status, notes string) {
	cust.CustomerStatus = status
	cust.IsVerified = status == custVerified
	cust.VerifiedAt = nil
	if cust.IsVerified {
		now := time.Now()
		cust.VerifiedAt = &now
	}
	if r := []rune(notes); len(r) > 255 { // batas kolom verified_notes
		notes = string(r[:255])
	}
	cust.VerifiedNotes = notes
}

// canVerifyCustomer: pelanggan & sales tidak boleh menyetujui legalitas.
func canVerifyCustomer(c *gin.Context) bool {
	if isUserPelanggan(c) || isUserSales(c) {
		utils.SendError(c, http.StatusForbidden, "Verifikasi pelanggan hanya bisa dilakukan Admin / APJ", nil)
		return false
	}
	return true
}

// denyPelanggan menolak akun pelanggan untuk aksi khusus Admin.
func denyPelanggan(c *gin.Context) bool {
	if isUserPelanggan(c) {
		utils.SendError(c, http.StatusForbidden, "Akun pelanggan tidak memiliki akses ini", nil)
		return true
	}
	return false
}

// ownsCustomer: akun pelanggan hanya boleh mengakses data sarananya sendiri; akun lain tidak dibatasi di sini.
func ownsCustomer(c *gin.Context, customerID uuid.UUID) bool {
	if !isUserPelanggan(c) {
		return true
	}
	var n int64
	database.DB.Model(&models.Customer{}).Where("id = ? AND user_id = ?", customerID, c.MustGet("user_id").(uuid.UUID)).Count(&n)
	if n == 0 {
		utils.SendError(c, http.StatusForbidden, "Anda hanya bisa mengakses data usaha Anda sendiri", nil)
		return false
	}
	return true
}

// ownsDocument: akun pelanggan hanya boleh mengakses dokumen sarananya sendiri.
func ownsDocument(c *gin.Context, entityType string, entityID uuid.UUID) bool {
	if !isUserPelanggan(c) {
		return salesOwnsDocument(c, entityType, entityID)
	}
	if entityType != "customer" { // SP pesanan dibaca lewat /customer-app/orders/:id
		utils.SendError(c, http.StatusForbidden, "Akun pelanggan tidak memiliki akses ke dokumen ini", nil)
		return false
	}
	return ownsCustomer(c, entityID)
}

// customerOfUser: data pelanggan milik akun login. Akun pelanggan lama yang belum terhubung dicocokkan
// lewat email / telepon yang terisi; akun karyawan tidak pernah dihubungkan.
func customerOfUser(user *models.User) *models.Customer {
	isCust := false
	for _, r := range user.Roles {
		n := strings.ToUpper(r.Name)
		isCust = isCust || strings.Contains(n, "PELANGGAN") || strings.Contains(n, "CUSTOMER")
	}
	if !isCust {
		return nil
	}
	var cust models.Customer
	if database.DB.Where("company_id = ? AND user_id = ?", user.CompanyID, user.ID).First(&cust).Error == nil {
		return &cust
	}
	if user.Email == "" && user.Phone == "" {
		return nil
	}
	if database.DB.Where("company_id = ? AND user_id IS NULL AND ((email <> '' AND email = ?) OR (phone <> '' AND phone = ?))",
		user.CompanyID, user.Email, user.Phone).First(&cust).Error != nil {
		return nil
	}
	cust.UserID = &user.ID
	database.DB.Model(&cust).Update("user_id", user.ID)
	return &cust
}

// updateOwnPublicCustomer: pelanggan umum hanya mengubah data diri, tanpa verifikasi.
func updateOwnPublicCustomer(c *gin.Context, cust *models.Customer, req *CustomerInput) {
	for dst, val := range map[*string]string{&cust.Name: req.Name, &cust.Phone: req.Phone, &cust.Email: req.Email,
		&cust.Address: req.Address, &cust.City: req.City, &cust.Province: req.Province} {
		if v := strings.TrimSpace(val); v != "" {
			*dst = v
		}
	}
	if err := database.DB.Save(cust).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan data", err.Error())
		return
	}
	utils.SendSuccess(c, "Data berhasil disimpan", cust)
}

// updateOwnCustomer: pelanggan mengubah data usahanya dari aplikasi. Kode, grup, wilayah, limit, tempo,
// keterangan dan status aktif tetap milik Admin. Perubahan data legalitas wajib diverifikasi ulang.
func updateOwnCustomer(c *gin.Context, cust *models.Customer, req *CustomerInput) {
	if !cust.IsPharmacyFacility && isApotekCompany(database.DB, cust.CompanyID) {
		updateOwnPublicCustomer(c, cust, req)
		return
	}
	if strings.TrimSpace(req.Name) == "" {
		utils.SendError(c, http.StatusBadRequest, "Nama usaha wajib diisi", nil)
		return
	}
	var changed []string
	legal := false
	set := func(label string, dst *string, val string, isLegal bool) {
		val = strings.TrimSpace(val)
		if *dst != val {
			*dst = val
			changed = append(changed, label)
			legal = legal || isLegal
		}
	}
	day := func(t *time.Time) string {
		if t == nil {
			return ""
		}
		return t.Format("2006-01-02")
	}
	setDate := func(label string, dst **time.Time, val *string) {
		if t := parseCustomerDate(val); day(*dst) != day(t) {
			*dst = t
			changed = append(changed, label)
			legal = true
		}
	}
	license := req.OperationalLicenseNumber
	if strings.TrimSpace(license) == "" {
		license = req.SIANumber
	}
	if cust.OperationalLicenseNumber == "" {
		cust.OperationalLicenseNumber = cust.SIANumber
	}
	set("Nama Usaha", &cust.Name, req.Name, true)
	if req.PharmacyType != "" {
		set("Jenis Fasilitas", &cust.PharmacyType, req.PharmacyType, true)
	}
	set("Alamat", &cust.Address, req.Address, true)
	set("Kota", &cust.City, req.City, true)
	set("Provinsi", &cust.Province, req.Province, true)
	set("NIB", &cust.NIB, req.NIB, true)
	set("No. Izin Operasional", &cust.OperationalLicenseNumber, license, true)
	cust.SIANumber = cust.OperationalLicenseNumber
	setDate("Masa Berlaku Izin", &cust.SIAExpiryDate, req.SIAExpiryDate)
	set("Nama Apoteker", &cust.APJName, req.APJName, true)
	set("No. STRA", &cust.APJSTRANumber, req.APJSTRANumber, true)
	set("No. SIPA", &cust.APJSIPANumber, req.APJSIPANumber, true)
	setDate("Masa Berlaku SIPA", &cust.APJSIPAExpiryDate, req.APJSIPAExpiryDate)
	set("NPWP", &cust.NPWP, req.NPWP, true)
	// Telepon wajib di aplikasi versi ini; aplikasi versi lama tidak mengirim kolom-kolom berikut → jangan dikosongkan
	if strings.TrimSpace(req.Phone) != "" {
		set("Nama NPWP", &cust.TaxName, req.TaxName, true)
		set("Alamat NPWP", &cust.TaxAddress, req.TaxAddress, true)
		set("NIK", &cust.NIK, req.NIK, true)
		set("NITKU", &cust.NITKU, req.NITKU, true)

		set("Kode Pos", &cust.ZipCode, req.ZipCode, false)
		set("Negara", &cust.Country, req.Country, false)
		set("Telepon", &cust.Phone, req.Phone, false)
		set("Fax", &cust.Fax, req.Fax, false)
		set("Kontak", &cust.ContactPerson, req.ContactPerson, false)
		set("E-mail", &cust.Email, req.Email, false)
		set("Telepon APJ", &cust.APJPhone, req.APJPhone, false)
		set("Email APJ", &cust.APJEmail, req.APJEmail, false)
		set("E-mail Pajak", &cust.TaxEmail, req.TaxEmail, false)
		set("No. Rekening", &cust.AccountNumber, req.AccountNumber, false)
		set("Nama Rekening", &cust.AccountName, req.AccountName, false)
		set("Bank", &cust.BankName, req.BankName, false)
	}

	resubmit := !cust.IsVerified && cust.CustomerStatus != custWaiting // mis. kirim ulang setelah ditolak
	if len(changed) == 0 && !resubmit {
		utils.SendSuccess(c, "Tidak ada perubahan data", cust)
		return
	}
	cust.IsPharmacyFacility = true
	reverify := cust.IsVerified && legal
	if reverify {
		setCustomerVerification(cust, custWaiting, "Data legalitas diubah pelanggan, menunggu verifikasi ulang")
	} else if !cust.IsVerified {
		setCustomerVerification(cust, custWaiting, "")
	}
	if err := database.DB.Save(cust).Error; err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal menyimpan data usaha", err.Error())
		return
	}

	body := "Mengirim ulang data untuk diverifikasi."
	if n := len(changed); n > 6 {
		body = fmt.Sprintf("Mengubah %s, dan %d data lain.", strings.Join(changed[:6], ", "), n-6)
	} else if n > 0 {
		body = "Mengubah " + strings.Join(changed, ", ") + "."
	}
	msg, level := "Data usaha berhasil disimpan", "info"
	if !cust.IsVerified {
		body += " Menunggu verifikasi Admin."
		msg, level = "Data usaha terkirim, menunggu verifikasi Admin", "warning"
	}
	pushCustomerWeb(cust, "customer_updated", level, "Pelanggan "+cust.Name+" memperbarui data", body)
	utils.SendSuccess(c, msg, cust)
}

// customerDocumentChanged: pelanggan mengunggah / mengganti / menghapus dokumen dari aplikasi.
func customerDocumentChanged(c *gin.Context, companyID, customerID uuid.UUID, docType, action string) {
	var cust models.Customer
	if database.DB.Where("id = ? AND company_id = ?", customerID, companyID).First(&cust).Error != nil {
		return
	}
	if !cust.IsVerified && cust.CustomerStatus != custWaiting && action != "menghapus" {
		setCustomerVerification(&cust, custWaiting, "")
		saveCustomerVerification(&cust)
	}
	if isUserPelanggan(c) {
		pushCustomerWeb(&cust, "customer_document", "warning", "Dokumen pelanggan "+cust.Name,
			fmt.Sprintf("Pelanggan %s dokumen %s dari aplikasi. Silakan diperiksa.", action, strings.ReplaceAll(docType, "_", " ")))
	}
}

// saveCustomerVerification hanya menyimpan kolom verifikasi; updated_at (versi data form) sengaja tidak berubah.
func saveCustomerVerification(cust *models.Customer) error {
	return database.DB.Model(cust).Select("customer_status", "is_verified", "verified_at", "verified_notes").UpdateColumns(cust).Error
}

// requiredCustomerDocsApproved: semua dokumen wajib sudah disetujui dan tidak ada yang masih menunggu / ditolak.
// Dokumen ditolak yang sudah diganti unggahan baru berjenis sama tidak dihitung.
func requiredCustomerDocsApproved(companyID, customerID uuid.UUID) bool {
	var docs []models.DocumentAttachment
	database.DB.Where("company_id = ? AND entity_type = 'customer' AND entity_id = ?", companyID, customerID).Order("created_at DESC").Find(&docs)
	return customerDocsComplete(docs)
}

// customerDocsComplete menerima dokumen terurut dari yang terbaru.
func customerDocsComplete(docs []models.DocumentAttachment) bool {
	alias := map[string]string{"IZIN_OPERASIONAL": "SIA", "IZIN_SARANA": "SIA", "SIPA_APJ": "SIPA", "STR_APJ": "STRA"}
	seen, approved := map[string]bool{}, map[string]bool{}
	for _, d := range docs {
		t := strings.ToUpper(d.DocumentType)
		if a, ok := alias[t]; ok {
			t = a
		}
		switch d.ApprovalStatus {
		case "APPROVED":
			approved[t] = true
		case "REJECTED":
			if !seen[t] {
				return false
			}
		default:
			return false
		}
		seen[t] = true
	}
	if approved["BUNDLE_ALL"] {
		return true
	}
	for _, t := range []string{"NIB", "SIA", "NPWP", "SIPA", "STRA"} {
		if !approved[t] {
			return false
		}
	}
	return true
}

// pushCustomerWeb: kabar ke web ERP bahwa pelanggan mendaftar / mengubah data / dokumen.
func pushCustomerWeb(cust *models.Customer, event, level, title, body string) {
	services.Realtime.SendToCompanyWeb(cust.CompanyID, map[string]string{
		"type": "fulfillment_web", "kind": "customer", "href": "/master/customers?focus=" + cust.ID.String(), "event": event, "level": level,
		"sale_id": cust.ID.String(), "invoice_no": cust.Code, "title": title, "body": body, "at": time.Now().Format(time.RFC3339Nano),
	})
}

// pushCustomerApp: kabar ke HP pelanggan. title kosong = hanya memuat ulang data di aplikasi yang terbuka.
func pushCustomerApp(cust *models.Customer, event, title, body string) {
	if cust.UserID == nil {
		return
	}
	userID, id := *cust.UserID, cust.ID.String()
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[Notif pelanggan] panic: %v", r)
			}
		}()
		data := map[string]string{"type": "customer", "event": event, "sale_id": id, "title": title, "body": body, "at": time.Now().Format(time.RFC3339Nano)}
		services.Realtime.SendToUsers([]uuid.UUID{userID}, data)
		if title == "" {
			return
		}
		var tokens []string
		database.DB.Model(&models.DeviceToken{}).Where("user_id = ?", userID).Pluck("token", &tokens)
		if invalid := services.FCM.Send(tokens, services.PushMessage{Title: title, Body: body, Tag: "customer-" + id, Data: data}); len(invalid) > 0 {
			database.DB.Unscoped().Where("token IN ?", invalid).Delete(&models.DeviceToken{})
		}
	}()
}

// pushCustomerVerification memberi tahu pelanggan hasil verifikasi terbaru.
func pushCustomerVerification(cust *models.Customer) {
	switch {
	case cust.IsVerified:
		pushCustomerApp(cust, "customer_verified", "Usaha Anda terverifikasi", cust.Name+" sudah diverifikasi dan disetujui Admin.")
	case cust.CustomerStatus == custRejected:
		pushCustomerApp(cust, "customer_rejected", "Verifikasi ditolak", cust.VerifiedNotes+". Perbaiki lalu kirim ulang dari menu Registrasi Usaha.")
	default:
		pushCustomerApp(cust, "customer_waiting", "Status: Menunggu Verifikasi", "Admin sedang memeriksa kembali data "+cust.Name+".")
	}
}
