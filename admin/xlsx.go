package admin

import (
	"archive/zip"
	"bufio"
	"encoding/xml"
	"io"
	"strconv"
	"strings"
	"time"
)

// xlsxWriter writes one sheet of an Excel workbook (Office Open XML) as
// rows arrive, straight into the response: the zip's entries are written
// in order and the sheet is the last, so no row is held in memory. Text
// goes in as inline strings, which Excel never runs as a formula.
type xlsxWriter struct {
	zip   *zip.Writer
	sheet *bufio.Writer
	row   int
}

// Cell styles, by their index in styles.xml's cellXfs.
const (
	xlsxPlain = iota
	xlsxHeader
	xlsxMoney
	xlsxDate
	xlsxDateTime
)

// xlsxCell is one value: a number when Number is set, else Text.
type xlsxCell struct {
	Text   string
	Number *float64
	Style  int
}

func newXLSX(out io.Writer, sheetName string) (*xlsxWriter, error) {
	z := zip.NewWriter(out)
	parts := []struct{ name, body string }{
		{"[Content_Types].xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/><Default Extension="xml" ContentType="application/xml"/><Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/><Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/><Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/></Types>`},
		{"_rels/.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/></Relationships>`},
		{"xl/workbook.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets><sheet name="` + xmlText(sheetTitle(sheetName)) + `" sheetId="1" r:id="rId1"/></sheets></workbook>`},
		{"xl/_rels/workbook.xml.rels", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/><Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/></Relationships>`},
		// cellXfs in the order of the xlsx* style constants: plain, bold
		// header, money (#,##0.00), date, date and time.
		{"xl/styles.xml", `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><numFmts count="2"><numFmt numFmtId="164" formatCode="yyyy-mm-dd"/><numFmt numFmtId="165" formatCode="yyyy-mm-dd hh:mm"/></numFmts><fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts><fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills><borders count="1"><border/></borders><cellStyleXfs count="1"><xf/></cellStyleXfs><cellXfs count="5"><xf/><xf fontId="1" applyFont="1"/><xf numFmtId="4" applyNumberFormat="1"/><xf numFmtId="164" applyNumberFormat="1"/><xf numFmtId="165" applyNumberFormat="1"/></cellXfs><cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>`},
	}
	for _, p := range parts {
		w, err := z.Create(p.name)
		if err != nil {
			return nil, err
		}
		if _, err := io.WriteString(w, p.body); err != nil {
			return nil, err
		}
	}
	w, err := z.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		return nil, err
	}
	x := &xlsxWriter{zip: z, sheet: bufio.NewWriterSize(w, 64<<10)}
	// The header row stays in view while scrolling.
	_, err = x.sheet.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><sheetViews><sheetView workbookViewId="0"><pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews><sheetData>`)
	return x, err
}

// Write adds one row. The row is put together first and written in one
// go, so a failed write is reported here and not on a later row.
func (x *xlsxWriter) Write(cells []xlsxCell) error {
	x.row++
	var b strings.Builder
	b.WriteString(`<row r="`)
	b.WriteString(strconv.Itoa(x.row))
	b.WriteString(`">`)
	for i, c := range cells {
		ref := columnLetters(i) + strconv.Itoa(x.row)
		switch {
		case c.Number != nil:
			b.WriteString(`<c r="` + ref + `"` + styleAttr(c.Style) + `><v>`)
			b.WriteString(strconv.FormatFloat(*c.Number, 'f', -1, 64))
			b.WriteString(`</v></c>`)
		case c.Text != "":
			b.WriteString(`<c r="` + ref + `" t="inlineStr"` + styleAttr(c.Style) + `><is><t xml:space="preserve">`)
			b.WriteString(xmlText(cellText(c.Text)))
			b.WriteString(`</t></is></c>`)
		}
	}
	b.WriteString(`</row>`)
	_, err := x.sheet.WriteString(b.String())
	return err
}

// Flush sends what is buffered on to the client.
func (x *xlsxWriter) Flush() error { return x.sheet.Flush() }

// Close ends the sheet and the workbook.
func (x *xlsxWriter) Close() error {
	if _, err := x.sheet.WriteString(`</sheetData></worksheet>`); err != nil {
		return err
	}
	if err := x.sheet.Flush(); err != nil {
		return err
	}
	return x.zip.Close()
}

func styleAttr(style int) string {
	if style == xlsxPlain {
		return ""
	}
	return ` s="` + strconv.Itoa(style) + `"`
}

// columnLetters turns 0 into A, 25 into Z, 26 into AA.
func columnLetters(i int) string {
	s := ""
	for i++; i > 0; i = (i - 1) / 26 {
		s = string(rune('A'+(i-1)%26)) + s
	}
	return s
}

// xmlText escapes text for XML and drops the control characters XML 1.0
// cannot hold at all.
func xmlText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r < 0x20 && r != '\t' && r != '\n' && r != '\r' {
			return -1
		}
		return r
	}, s)
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

// sheetTitle keeps a sheet name within Excel's rules: 31 characters, none
// of []:*?/\.
func sheetTitle(name string) string {
	name = strings.Map(func(r rune) rune {
		if strings.ContainsRune(`[]:*?/\`, r) {
			return '-'
		}
		return r
	}, name)
	if r := []rune(name); len(r) > 31 {
		name = string(r[:31])
	}
	if name == "" {
		return "Sheet1"
	}
	return name
}

// excelDate is a time as Excel's serial day number (days since
// 1899-12-30), in the time's own zone, as it would be read on screen.
func excelDate(t time.Time) float64 {
	y, m, d := t.Date()
	day := time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24
	return day + float64(t.Hour()*3600+t.Minute()*60+t.Second())/86400
}

// maxCellText is the most characters Excel keeps in a cell; a longer one
// makes it offer to repair the file.
const maxCellText = 32767

// cellText is s cut to what a cell holds, ending in "…" when cut. Excel
// counts UTF-16 units.
func cellText(s string) string {
	if len(s) <= maxCellText/3 {
		return s // even in 3-byte characters it fits
	}
	units := 0
	for i, r := range s {
		n := 1
		if r > 0xFFFF {
			n = 2
		}
		if units+n > maxCellText-1 {
			return s[:i] + "…"
		}
		units += n
	}
	return s
}
