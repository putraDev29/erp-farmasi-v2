package services

import (
	"regexp"
	"strings"
	"unicode"
)

// Bentuk sediaan obat (kolom products.dosage_form).
const (
	FormTabletKapsul = "TABLET_KAPSUL"
	FormSirup        = "SIRUP"
	FormInjeksi      = "INJEKSI"
	FormSalep        = "SALEP"
	FormTetes        = "TETES"
	FormLainnya      = "LAINNYA"
)

var DosageForms = []string{FormTabletKapsul, FormSirup, FormInjeksi, FormSalep, FormTetes, FormLainnya}

func ValidDosageForm(f string) bool {
	if f == "" {
		return true
	}
	for _, x := range DosageForms {
		if x == f {
			return true
		}
	}
	return false
}

// SuggestRack: rak yang seharusnya untuk obat ini. Prekursor, OOT, injeksi, dan salep punya rak sendiri (golongan hukum
// diutamakan, lalu bentuk sediaan); selain itu rak sesuai huruf pertama nama obat.
func SuggestRack(name, classification, dosageForm string) (code, reason string) {
	switch strings.ToUpper(strings.TrimSpace(classification)) {
	case "PREKURSOR":
		return "PREKURSOR", "Golongan prekursor"
	case "OOT":
		return "OOT", "Golongan obat obat tertentu (OOT)"
	}
	switch strings.ToUpper(strings.TrimSpace(dosageForm)) {
	case FormInjeksi:
		return "INJEKSI", "Bentuk sediaan injeksi"
	case FormSalep:
		return "SALEP", "Bentuk sediaan salep / krim"
	}
	for _, r := range strings.TrimSpace(name) {
		if unicode.IsLetter(r) {
			return strings.ToUpper(string(r)), "Huruf pertama nama obat"
		}
		if unicode.IsDigit(r) {
			return "0-9", "Nama obat diawali angka"
		}
	}
	return "LAIN", "Nama obat tanpa huruf"
}

var dosageGuess = []struct {
	form string
	re   *regexp.Regexp
}{
	{FormInjeksi, regexp.MustCompile(`(?i)\b(injeksi|inj|ampul|ampul?e?|vial|infus)\b`)},
	{FormSalep, regexp.MustCompile(`(?i)\b(salep|krim|cream|gel|ointment|oint)\b`)},
	{FormTetes, regexp.MustCompile(`(?i)\b(tetes|tts|drop|drops|eye|ear)\b`)},
	{FormSirup, regexp.MustCompile(`(?i)\b(sirup|syrup|syr|suspensi|susp|elixir)\b`)},
	{FormTabletKapsul, regexp.MustCompile(`(?i)\b(tablet|tab|kaplet|caplet|kapsul|caps|softgel)\b`)},
}

// GuessDosageForm menebak bentuk sediaan dari kata di nama obat. Hanya tebakan awal untuk dikoreksi Admin.
func GuessDosageForm(name string) string {
	for _, g := range dosageGuess {
		if g.re.MatchString(name) {
			return g.form
		}
	}
	return ""
}
