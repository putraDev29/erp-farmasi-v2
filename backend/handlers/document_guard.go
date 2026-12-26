package handlers

import (
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"

	"farmasi/backend/database"
	"farmasi/backend/models"
	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// Dokumen "Wajib" CDOB yang harus sudah diunggah sebelum Admin boleh menyetujui
// transaksi. Daftar ini sama dengan checklist di komponen PbfDocumentUpload (frontend).
//
// Kunci map = entity_type pada DocumentAttachment.
type requiredDoc struct {
	DocType string
	Title   string
}

var requiredCDOBDocs = map[string][]requiredDoc{
	"purchase": {
		{"FAKTUR_PBF", "Faktur Asli PBF / Distributor"},
		{"SURAT_JALAN", "Surat Jalan"},
	},
	"purchase_return": {
		{"NOTA_RETUR", "Nota Retur Pembelian Asli"},
		{"SURAT_JALAN_RETUR", "Surat Jalan / Resi Pengiriman ke PBF"},
	},
	"sales_return": {
		{"NOTA_RETUR_PELANGGAN", "Nota Permohonan Retur dari Pelanggan"},
		{"SURAT_JALAN_RETUR", "Surat Jalan / Tanda Terima Fisik Barang Masuk"},
	},
}

// docBundleAll: unggahan "Bundle Lengkap Semua Dokumen" dianggap memenuhi semua dokumen wajib.
const docBundleAll = "BUNDLE_ALL"

// cdobGuardEnabled: penjagaan menyala secara bawaan. Set CDOB_DOCUMENT_GUARD=off
// untuk mematikannya (misalnya saat migrasi data lama yang dokumennya belum dipindai).
func cdobGuardEnabled() bool {
	return strings.ToLower(strings.TrimSpace(os.Getenv("CDOB_DOCUMENT_GUARD"))) != "off"
}

// missingRequiredDocs mengembalikan judul dokumen wajib yang belum diunggah untuk satu transaksi.
func missingRequiredDocs(companyID uuid.UUID, entityType string, entityID uuid.UUID) []string {
	reqs := requiredCDOBDocs[entityType]
	if len(reqs) == 0 {
		return nil
	}
	var types []string
	database.DB.Model(&models.DocumentAttachment{}).
		Where("company_id = ? AND entity_type = ? AND entity_id = ?", companyID, entityType, entityID).
		Distinct().Pluck("document_type", &types)
	have := map[string]bool{}
	for _, t := range types {
		have[t] = true
	}
	if have[docBundleAll] {
		return nil
	}
	var missing []string
	for _, r := range reqs {
		if !have[r.DocType] {
			missing = append(missing, r.Title)
		}
	}
	return missing
}

// requireCDOBDocuments menolak persetujuan Admin bila dokumen wajib belum lengkap.
// Hanya berlaku untuk unit usaha PBF; Apotek eceran tidak dikenai penjagaan ini.
// Mengembalikan true bila boleh lanjut. Bila false, respons error sudah dikirim.
func requireCDOBDocuments(c *gin.Context, companyID uuid.UUID, entityType string, entityID uuid.UUID, label string) bool {
	if !cdobGuardEnabled() {
		return true
	}
	var bt string
	database.DB.Model(&models.Company{}).Where("id = ?", companyID).Pluck("business_type", &bt)
	if strings.ToUpper(strings.TrimSpace(bt)) == "APOTEK" {
		return true
	}
	missing := missingRequiredDocs(companyID, entityType, entityID)
	if len(missing) == 0 {
		return true
	}
	utils.SendError(c, http.StatusBadRequest,
		fmt.Sprintf("Persetujuan %s ditolak: dokumen wajib CDOB belum diunggah (%s). Unggah dokumennya di bagian Dokumen terlebih dahulu.",
			label, strings.Join(missing, "; ")), nil)
	return false
}

// requireSPForSpecialDrugs menolak persetujuan pesanan penjualan PBF yang berisi obat golongan
// khusus (narkotika, psikotropika, prekursor, OOT) bila scan Surat Pesanan belum diunggah.
// Nomor SP di data saja tidak cukup sebagai bukti saat pemeriksaan. Pelanggan kasir dan unit
// Apotek tidak dikenai. Mengembalikan true bila boleh lanjut; bila false, respons sudah dikirim.
func requireSPForSpecialDrugs(c *gin.Context, companyID uuid.UUID, so *models.SalesOrder) bool {
	if !cdobGuardEnabled() {
		return true
	}
	var bt string
	database.DB.Model(&models.Company{}).Where("id = ?", companyID).Pluck("business_type", &bt)
	if strings.ToUpper(strings.TrimSpace(bt)) == "APOTEK" {
		return true
	}
	if so.Customer != nil && (strings.EqualFold(so.Customer.Code, "KASIR") || strings.EqualFold(so.Customer.Name, "KASIR")) {
		return true
	}
	classes := map[string]bool{}
	for _, it := range so.Items {
		if it.Product == nil {
			continue
		}
		cls := strings.ToUpper(strings.TrimSpace(it.Product.DrugClassification))
		if _, ok := specialSPClass[cls]; ok {
			classes[cls] = true
		}
	}
	if len(classes) == 0 {
		return true
	}
	var types []string
	database.DB.Model(&models.DocumentAttachment{}).
		Where("company_id = ? AND entity_type = ? AND entity_id = ?", companyID, "sales_order", so.ID).
		Distinct().Pluck("document_type", &types)
	for _, t := range types {
		if t == "SURAT_PESANAN" || t == docBundleAll {
			return true
		}
	}
	names := make([]string, 0, len(classes))
	for cls := range classes {
		names = append(names, cls)
	}
	sort.Strings(names)
	utils.SendError(c, http.StatusBadRequest,
		fmt.Sprintf("Persetujuan pesanan ditolak: pesanan berisi obat %s, scan Surat Pesanan (SP) khusus dari pelanggan wajib diunggah dulu di bagian Dokumen pesanan.",
			strings.Join(names, ", ")), nil)
	return false
}
