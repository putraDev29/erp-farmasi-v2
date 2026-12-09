package handlers

import (
	"testing"

	"github.com/google/uuid"
)

func TestAllocateSalePayments(t *testing.T) {
	pay := func(m string, a float64) CheckoutPayment { return CheckoutPayment{Method: m, Amount: a} }
	cases := []struct {
		name string
		in   []CheckoutPayment
		net  float64
		want []float64
	}{
		{"tunai + qris pas", []CheckoutPayment{pay("CASH", 100000), pay("EMONEY", 150000)}, 250000, []float64{100000, 150000}},
		{"kembalian dari tunai", []CheckoutPayment{pay("CASH", 120000), pay("CARD", 150000)}, 250000, []float64{100000, 150000}},
		{"satu metode", []CheckoutPayment{pay("CASH", 50000)}, 42500, []float64{42500}},
		{"pembulatan", []CheckoutPayment{pay("CASH", 100), pay("CARD", 50.3)}, 150.33, []float64{100, 50.33}},
	}
	for _, c := range cases {
		got := allocateSalePayments(c.in, c.net)
		for i := range c.want {
			if got[i] != c.want[i] {
				t.Errorf("%s: dapat %v, harusnya %v", c.name, got, c.want)
				break
			}
		}
	}
}

func TestValidateKasirPaymentSplit(t *testing.T) {
	em := uuid.New()
	check := func(cash, qris, total float64, ok bool) {
		t.Helper()
		ps := []CheckoutPayment{{Method: "CASH", Amount: cash}, {Method: "EMONEY", EMoneyID: &em, Amount: qris}}
		if msg := validateKasirPayment(ps, cash+qris, total); (msg == "") != ok {
			t.Errorf("%v + %v untuk %v: pesan %q", cash, qris, total, msg)
		}
	}
	check(100000, 150000, 250000, true)
	check(100000, 140000, 250000, false)
	check(100000, 160000, 250000, false)
	check(-50000, 300000, 250000, false)
	check(0, 250000, 250000, false)
}
