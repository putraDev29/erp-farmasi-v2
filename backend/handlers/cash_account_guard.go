package handlers

import (
	"fmt"

	"farmasi/backend/models"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Akun lawan yang boleh dipilih di Kas Masuk dan Kas Keluar. Tanpa batas ini, pemasukan bisa tercatat
// di akun beban (mengurangi beban, bukan menambah pendapatan) dan pengeluaran di akun pendapatan,
// sehingga laporan laba rugi salah walau neraca saldo tetap seimbang.
//
//	Kas Masuk : pendapatan, modal, kewajiban
//	Kas Keluar: beban, aset (bukan kas/bank), kewajiban, modal (prive)
var (
	cashInAllowedTypes  = map[string]bool{"REVENUE": true, "EQUITY": true, "LIABILITY": true}
	cashOutAllowedTypes = map[string]bool{"EXPENSE": true, "ASSET": true, "LIABILITY": true, "EQUITY": true}
)

func cashCounterAccountAllowed(trxType string, acc models.Account) bool {
	if trxType != "IN" && trxType != "OUT" {
		return true
	}
	if acc.IsHeader || acc.Subtype == "CASH_BANK" {
		return false
	}
	switch trxType {
	case "IN":
		return cashInAllowedTypes[acc.Type]
	case "OUT":
		return cashOutAllowedTypes[acc.Type]
	}
	return true
}

func cashCounterTypesLabel(trxType string) string {
	if trxType == "IN" {
		return "pendapatan, modal, atau kewajiban"
	}
	return "beban, aset (selain kas/bank), kewajiban, atau modal"
}

// validateCashCounterAccounts memeriksa akun lawan (baris item atau akun lawan tunggal) transaksi kas masuk/keluar.
// Mengembalikan pesan kesalahan siap tampil, atau "" bila semua akun sah.
func validateCashCounterAccounts(tx *gorm.DB, companyID uuid.UUID, trxType string, ids []uuid.UUID) string {
	if trxType != "IN" && trxType != "OUT" {
		return ""
	}
	seen := map[uuid.UUID]bool{}
	for _, id := range ids {
		if id == uuid.Nil || seen[id] {
			continue
		}
		seen[id] = true
		var acc models.Account
		if err := tx.Where("id = ? AND company_id = ?", id, companyID).First(&acc).Error; err != nil {
			return "Akun lawan tidak ditemukan"
		}
		if !cashCounterAccountAllowed(trxType, acc) {
			kind := "Kas Masuk"
			if trxType == "OUT" {
				kind = "Kas Keluar"
			}
			return fmt.Sprintf("Akun %s %s tidak boleh dipakai di %s. Pilih akun %s.", acc.Code, acc.Name, kind, cashCounterTypesLabel(trxType))
		}
	}
	return ""
}
