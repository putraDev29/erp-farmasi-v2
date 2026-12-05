package handlers

import "strings"

// inclusiveEndDate: filter "sampai tanggal" harus mencakup seluruh hari itu.
// "2026-11-21" -> "2026-11-21 23:59:59"; nilai yang sudah memuat jam dibiarkan.
func inclusiveEndDate(s string) string {
	s = strings.TrimSpace(s)
	if len(s) == 10 {
		return s + " 23:59:59"
	}
	return s
}
