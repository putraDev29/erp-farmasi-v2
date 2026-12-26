package handlers

import (
	"bytes"
	"fmt"
	"net/http"
	"strings"
	"time"

	"farmasi/backend/utils"

	"github.com/gin-gonic/gin"
	"github.com/jung-kurt/gofpdf"
)

// PDF tabel umum (daftar item, kartu stok, dst). Browser mengirim baris yang sedang tampil, server hanya menata
// menjadi PDF; tidak ada data baru yang dibaca dari database, jadi isinya persis sama dengan layar.

const (
	tablePDFMaxRows = 20000
	tablePDFMaxCols = 24
)

type tablePDFCol struct {
	Title  string  `json:"title"`
	Weight float64 `json:"weight"`
	Align  string  `json:"align"` // L, R, C
}

type tablePDFReq struct {
	Title     string        `json:"title"`
	Subtitle  string        `json:"subtitle"`
	Landscape bool          `json:"landscape"`
	Columns   []tablePDFCol `json:"columns"`
	Rows      [][]string    `json:"rows"`
	Footer    string        `json:"footer"`
}

// TablePDF POST /reports/table-pdf
func TablePDF(c *gin.Context) {
	var req tablePDFReq
	if err := c.ShouldBindJSON(&req); err != nil {
		utils.SendError(c, http.StatusBadRequest, "Data tabel tidak valid", err)
		return
	}
	if n := len(req.Columns); n == 0 || n > tablePDFMaxCols {
		utils.SendError(c, http.StatusBadRequest, "Jumlah kolom tidak valid", nil)
		return
	}
	if len(req.Rows) > tablePDFMaxRows {
		utils.SendError(c, http.StatusBadRequest, fmt.Sprintf("Terlalu banyak baris (maksimal %d). Persempit filter dulu", tablePDFMaxRows), nil)
		return
	}
	data, err := renderTablePDF(req)
	if err != nil {
		utils.SendError(c, http.StatusInternalServerError, "Gagal membuat PDF", err)
		return
	}
	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", `inline; filename="tabel.pdf"`)
	c.Data(http.StatusOK, "application/pdf", data)
}

func renderTablePDF(req tablePDFReq) ([]byte, error) {
	orient := "P"
	if req.Landscape {
		orient = "L"
	}
	p := gofpdf.New(orient, "mm", "A4", "")
	tr := p.UnicodeTranslatorFromDescriptor("")
	p.SetMargins(10, 10, 10)
	p.SetAutoPageBreak(false, 10)
	p.AliasNbPages("")
	pageW, pageH := p.GetPageSize()
	usable := pageW - 20

	// Lebar kolom proporsional terhadap bobot.
	var sum float64
	for i := range req.Columns {
		if req.Columns[i].Weight <= 0 {
			req.Columns[i].Weight = 1
		}
		sum += req.Columns[i].Weight
	}
	widths := make([]float64, len(req.Columns))
	for i, col := range req.Columns {
		widths[i] = usable * col.Weight / sum
	}

	const lineH = 3.8
	const fs = 7.0
	footer := tr(strings.TrimSpace(req.Footer))
	p.SetFooterFunc(func() {
		p.SetY(-8)
		p.SetFont("Arial", "I", 6.5)
		p.CellFormat(usable/2, 4, footer, "", 0, "L", false, 0, "")
		p.CellFormat(usable/2, 4, fmt.Sprintf("Halaman %d dari {nb}", p.PageNo()), "", 0, "R", false, 0, "")
	})

	header := func() {
		p.SetFont("Arial", "B", fs)
		p.SetFillColor(226, 232, 240)
		x, y := p.GetXY()
		h := lineH + 1.4
		for i, col := range req.Columns {
			p.Rect(x, y, widths[i], h, "DF")
			p.SetXY(x, y+0.7)
			p.CellFormat(widths[i], lineH, tr(clipText(p, col.Title, widths[i]-2)), "", 0, alignOf(col.Align, "L"), false, 0, "")
			x += widths[i]
		}
		p.SetXY(10, y+h)
	}
	newPage := func(first bool) {
		p.AddPage()
		p.SetXY(10, 10)
		if first {
			p.SetFont("Arial", "B", 13)
			p.CellFormat(usable, 6, tr(strings.TrimSpace(req.Title)), "", 1, "L", false, 0, "")
			if sub := strings.TrimSpace(req.Subtitle); sub != "" {
				p.SetFont("Arial", "", 8)
				p.MultiCell(usable, 4, tr(sub), "", "L", false)
			}
			p.SetFont("Arial", "", 7)
			p.CellFormat(usable, 4, tr("Dicetak "+time.Now().Format("02/01/2006 15:04")), "", 1, "L", false, 0, "")
			p.Ln(1.5)
		}
		header()
	}
	newPage(true)

	p.SetFont("Arial", "", fs)
	for ri, row := range req.Rows {
		cells := make([][]string, len(req.Columns))
		lines := 1
		for i := range req.Columns {
			txt := ""
			if i < len(row) {
				txt = strings.ReplaceAll(row[i], "\r", "")
			}
			var ls []string
			for _, seg := range strings.Split(txt, "\n") {
				for _, l := range p.SplitText(tr(seg), widths[i]-2) {
					ls = append(ls, string(l))
				}
			}
			if len(ls) == 0 {
				ls = []string{""}
			}
			cells[i] = ls
			if len(ls) > lines {
				lines = len(ls)
			}
		}
		h := float64(lines)*lineH + 1.2
		if p.GetY()+h > pageH-14 {
			newPage(false)
			p.SetFont("Arial", "", fs)
		}
		x, y := p.GetXY()
		if ri%2 == 1 {
			p.SetFillColor(248, 250, 252)
		} else {
			p.SetFillColor(255, 255, 255)
		}
		for i, col := range req.Columns {
			p.Rect(x, y, widths[i], h, "DF")
			for li, l := range cells[i] {
				p.SetXY(x+1, y+0.6+float64(li)*lineH)
				p.CellFormat(widths[i]-2, lineH, l, "", 0, alignOf(col.Align, "L"), false, 0, "")
			}
			x += widths[i]
		}
		p.SetXY(10, y+h)
	}
	if len(req.Rows) == 0 {
		p.SetFont("Arial", "I", 8)
		p.CellFormat(usable, 8, tr("Tidak ada data"), "", 1, "C", false, 0, "")
	}

	var buf bytes.Buffer
	if err := p.Output(&buf); err != nil {
		return nil, err
	}
	return []byte(buf.String()), nil
}

func alignOf(a, def string) string {
	switch strings.ToUpper(strings.TrimSpace(a)) {
	case "R":
		return "R"
	case "C":
		return "C"
	case "L":
		return "L"
	}
	return def
}

// clipText memotong judul kolom yang lebih lebar dari kolomnya.
func clipText(p *gofpdf.Fpdf, s string, w float64) string {
	if p.GetStringWidth(s) <= w {
		return s
	}
	r := []rune(s)
	for len(r) > 1 && p.GetStringWidth(string(r)+"…") > w {
		r = r[:len(r)-1]
	}
	return string(r)
}
