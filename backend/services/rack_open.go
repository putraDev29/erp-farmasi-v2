package services

import "math"

// OpenBoxResult: hasil alokasi scan satu batch terhadap sisa dus terbuka.
type OpenBoxResult struct {
	FromRemainder float64 // item yang diambil dari sisa dus yang sudah terbuka
	NewBoxes      int     // dus baru yang harus dibuka untuk sisa scan
	Remainder     float64 // sisa item batch ini sesudah selesai (dus terbuka yang belum habis)
}

// AllocateOpenBoxes menghitung, per batch, dus baru yang terbuka dan sisa dus terbuka dari jumlah item yang di-scan.
// Sisa dus terbuka dihabiskan lebih dulu; kekurangannya membuka dus baru (dibulatkan ke atas). Dus yang tidak perlu
// dibuka tetap tertutup. perBox = isi satu dus dalam satuan tujuan.
func AllocateOpenBoxes(perBox float64, remainder map[string]float64, scanned map[string]int) map[string]OpenBoxResult {
	out := map[string]OpenBoxResult{}
	batches := map[string]bool{}
	for b := range remainder {
		batches[b] = true
	}
	for b := range scanned {
		batches[b] = true
	}
	for b := range batches {
		rem, sc := remainder[b], float64(scanned[b])
		use := math.Min(rem, sc)
		left := sc - use
		boxes := 0
		if left > 1e-9 && perBox > 0 {
			boxes = int(math.Ceil(left/perBox - 1e-9))
		}
		out[b] = OpenBoxResult{FromRemainder: use, NewBoxes: boxes, Remainder: rem - use + float64(boxes)*perBox - left}
	}
	return out
}
