package handlers

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"farmasi/backend/services"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Saldo awal akun dibukukan sebagai SATU jurnal pembuka (ref INITIAL_BALANCE) yang selalu dibangun ulang dari seluruh
// catatan saldo awal akun perusahaan, dan hanya boleh dibuat bila total debit sama dengan total kredit.
// Catatan saldo awal (initial_balance_entries) tetap disimpan untuk layar Saldo Awal Perkiraan; aturan anti-hitung-ganda
// (akun yang sudah punya jurnal INITIAL_BALANCE tidak menambahkan catatannya lagi) menjaga saldo tetap satu kali dihitung.

const openingAccountsJournalRef = "SALDO-AWAL-AKUN"

// openingRp: "Rp 1.234.567" (sen hanya ditampilkan bila ada).
func openingRp(v float64) string {
	s := strconv.FormatFloat(math.Round(v*100)/100, 'f', 2, 64)
	ip, fp, _ := strings.Cut(s, ".")
	neg := strings.HasPrefix(ip, "-")
	ip = strings.TrimPrefix(ip, "-")
	var b []byte
	for i := 0; i < len(ip); i++ {
		if i > 0 && (len(ip)-i)%3 == 0 {
			b = append(b, '.')
		}
		b = append(b, ip[i])
	}
	out := string(b)
	if fp != "00" {
		out += "," + fp
	}
	if neg {
		out = "-" + out
	}
	return "Rp " + out
}

// rebuildOpeningAccountsJournal membangun ulang jurnal saldo awal dari catatan saldo awal akun di database.
// Tidak seimbang → kesalahan (pemanggil membatalkan transaksi). Tidak ada catatan → jurnal lama saja yang dihapus.
func rebuildOpeningAccountsJournal(tx *gorm.DB, companyID, branchID, userID uuid.UUID) error {
	type line struct {
		Code   string
		Name   string
		Debit  float64
		Credit float64
		Date   time.Time
	}
	var lines []line
	if err := tx.Raw(`SELECT a.code AS code, a.name AS name, i.debit AS debit, i.credit AS credit, i.date AS date
		FROM initial_balance_entries i JOIN accounts a ON a.id = i.account_id AND a.deleted_at IS NULL
		WHERE i.company_id = ? AND i.type = 'ACCOUNT' AND i.deleted_at IS NULL AND (i.debit > 0 OR i.credit > 0)
		ORDER BY a.code`, companyID).Scan(&lines).Error; err != nil {
		return err
	}
	var totalD, totalC float64
	var first time.Time
	for _, l := range lines {
		totalD += l.Debit
		totalC += l.Credit
		if first.IsZero() || l.Date.Before(first) {
			first = l.Date
		}
	}
	totalD, totalC = math.Round(totalD*100)/100, math.Round(totalC*100)/100
	if math.Abs(totalD-totalC) > 0.005 {
		return docErr(fmt.Sprintf("Saldo awal tidak seimbang: total debit %s, total kredit %s (selisih %s). Samakan dulu debit dan kredit, lalu simpan lagi",
			openingRp(totalD), openingRp(totalC), openingRp(math.Abs(totalD-totalC))))
	}
	services.DeleteJournalByRef(tx, companyID, "INITIAL_BALANCE", openingAccountsJournalRef)
	if len(lines) > 0 {
		entries := make([]services.JournalEntryParam, 0, len(lines))
		for _, l := range lines {
			entries = append(entries, services.JournalEntryParam{AccountCode: l.Code, Debit: l.Debit, Credit: l.Credit, Description: "Saldo awal " + l.Name})
		}
		if _, err := services.PostDoubleEntryJournal(tx, services.JournalPostParams{CompanyID: companyID, BranchID: branchID, Date: first,
			RefType: "INITIAL_BALANCE", RefNo: openingAccountsJournalRef, Description: "Saldo Awal Akun Perkiraan", CreatedBy: userID, Entries: entries}); err != nil {
			return err
		}
	}
	return services.SyncAllAccountBalances(tx, companyID)
}

// dropOpeningAccountsJournal: perubahan satu per satu lewat jalur lain membuat jurnal lama basi. Jurnalnya dihapus agar
// saldo kembali dihitung dari catatan saldo awal; jurnal dibuat lagi saat saldo awal akun disimpan dari layar.
func dropOpeningAccountsJournal(tx *gorm.DB, companyID uuid.UUID) error {
	if services.DeleteJournalByRef(tx, companyID, "INITIAL_BALANCE", openingAccountsJournalRef) {
		return services.SyncAllAccountBalances(tx, companyID)
	}
	return nil
}
