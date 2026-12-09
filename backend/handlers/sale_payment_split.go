package handlers

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"farmasi/backend/models"
	"farmasi/backend/services"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

// Satu transaksi penjualan bisa dibayar dengan beberapa metode (mis. 100.000 tunai + 150.000 QRIS).
// Tiap metode dibukukan ke akun kas/bank-nya sendiri supaya kas laci hanya berisi uang tunai.

// saleCashLine: penerimaan bersih (setelah kembalian) satu metode bayar.
type saleCashLine struct {
	Account models.Account
	Label   string
	Amount  float64
}

func isCashMethod(method string) bool {
	m := strings.ToUpper(strings.TrimSpace(method))
	return m == "CASH" || m == "TUNAI"
}

func salePaymentLabel(p models.SalePayment) string {
	switch strings.ToUpper(strings.TrimSpace(p.Method)) {
	case "CASH", "TUNAI":
		return "TUNAI"
	case "CARD", "KARTU", "CREDIT_CARD":
		return "KARTU"
	case "EMONEY", "QRIS":
		if p.EMoney != nil && p.EMoney.Code != "" {
			return p.EMoney.Code
		}
		return "E-MONEY / QRIS"
	}
	return strings.ToUpper(p.Method)
}

// allocateSalePayments membagi penerimaan bersih ke tiap pembayaran. Kembalian dipotong dari uang tunai
// lebih dulu. Jumlah hasil selalu sama dengan effectivePaid (dibulatkan 2 desimal).
func allocateSalePayments(payments []CheckoutPayment, effectivePaid float64) []float64 {
	out := make([]float64, len(payments))
	var sum float64
	for i, p := range payments {
		out[i] = round2(math.Max(0, p.Amount))
		sum += out[i]
	}
	excess := round2(sum - effectivePaid)
	if excess < 0 && len(out) > 0 {
		out[len(out)-1] = round2(out[len(out)-1] - excess)
		return out
	}
	for _, cashPass := range []bool{true, false} {
		for i := len(out) - 1; i >= 0 && excess > 0; i-- {
			if isCashMethod(payments[i].Method) != cashPass {
				continue
			}
			cut := math.Min(out[i], excess)
			out[i] = round2(out[i] - cut)
			excess = round2(excess - cut)
		}
	}
	return out
}

// resolveSalePaymentAccounts mengisi AccountID tiap pembayaran dan mengembalikan baris penerimaan kas/bank.
// Urutan akun: pilihan per pembayaran, akun kas transaksi, lalu bawaan menurut metode.
func resolveSalePaymentAccounts(tx *gorm.DB, companyID uuid.UUID, req *CheckoutRequest, saleType string, effectivePaid float64) ([]saleCashLine, error) {
	amounts := allocateSalePayments(req.Payments, effectivePaid)
	lines := make([]saleCashLine, 0, len(amounts))
	for i := range req.Payments {
		p := &req.Payments[i]
		var acc models.Account
		if p.AccountID != nil && *p.AccountID != uuid.Nil {
			if err := tx.Where("company_id = ? AND id = ? AND is_header = false", companyID, *p.AccountID).First(&acc).Error; err != nil {
				return nil, errors.New("Akun kas/bank pembayaran tidak ditemukan")
			}
		} else {
			one := *req
			one.Payments = []CheckoutPayment{*p}
			code := resolveSaleCashAccountCode(tx, one, saleType)
			if err := tx.Where("company_id = ? AND code = ?", companyID, code).First(&acc).Error; err != nil {
				return nil, fmt.Errorf("Akun kas/bank %s tidak ditemukan", code)
			}
			p.AccountID = &acc.ID
		}
		if amounts[i] <= 0 {
			continue
		}
		sp := models.SalePayment{Method: p.Method}
		if p.EMoneyID != nil {
			var em models.EMoney
			if err := tx.Where("company_id = ? AND id = ?", companyID, *p.EMoneyID).First(&em).Error; err == nil {
				sp.EMoney = &em
			}
		}
		lines = append(lines, saleCashLine{Account: acc, Label: salePaymentLabel(sp), Amount: amounts[i]})
	}
	return lines, nil
}

// createSplitSaleCashTransactions mencatat satu kas masuk per metode bayar.
func createSplitSaleCashTransactions(tx *gorm.DB, sale *models.Sale, companyID, branchID, userID uuid.UUID, lines []saleCashLine) error {
	var revenueAcc models.Account
	tx.Where("company_id = ? AND code = '4-1000'", companyID).Limit(1).Find(&revenueAcc)
	customerName := "Pelanggan Umum"
	var customer models.Customer
	if err := tx.Select("id, name").First(&customer, sale.CustomerID).Error; err == nil && customer.Name != "" {
		customerName = customer.Name
	}
	for _, l := range lines {
		trxNo, err := services.GenerateDocNumber(tx, companyID, "BKM")
		if err != nil {
			return err
		}
		trx := models.CashTransaction{
			CompanyID:      companyID,
			BranchID:       branchID,
			TrxNo:          trxNo,
			Date:           sale.Date,
			Type:           "IN",
			AccountID:      l.Account.ID,
			Amount:         l.Amount,
			PayeeRecipient: customerName,
			Description:    fmt.Sprintf("Penerimaan Kas/Bank Penjualan Faktur %s (%s) - %s", sale.InvoiceNo, customerName, l.Label),
			CreatedBy:      userID,
		}
		if revenueAcc.ID != uuid.Nil {
			trx.OppositeAccID = &revenueAcc.ID
		}
		if err := tx.Create(&trx).Error; err != nil {
			return err
		}
	}
	return nil
}

// settleKasirPayment menyerap selisih pembulatan (maks. 0,5) ke pembayaran terakhir sehingga
// jumlah semua metode sama persis dengan total tagihan. Dipanggil setelah validateKasirPayment.
func settleKasirPayment(payments []CheckoutPayment, totalPaid, totalAmount float64) float64 {
	last := len(payments) - 1
	if adj := payments[last].Amount + totalAmount - totalPaid; adj > 0 {
		payments[last].Amount = adj
		return totalAmount
	}
	return totalPaid
}
