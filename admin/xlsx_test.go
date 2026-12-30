package admin_test

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"errors"
	"io"
	"strings"
	"testing"
)

func TestExportExcel(t *testing.T) {
	client := newProductApp(t)
	client.PostJSON("/admin/api/r/products", map[string]any{"name": `=HYPERLINK("x")`, "price": 123456, "opens": "09:00", "features": []any{"wifi"}}).AssertCreated()
	client.PostJSON("/admin/api/r/products", map[string]any{"name": "Tea & <milk>", "price": 350}).AssertCreated()

	res := client.Get("/admin/api/r/products/export?format=xlsx").AssertOK()
	if ct := res.Header.Get("Content-Type"); ct != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" {
		t.Fatalf("content type %q", ct)
	}
	if cd := res.Header.Get("Content-Disposition"); !strings.Contains(cd, ".xlsx") {
		t.Fatalf("file name %q", cd)
	}

	book, err := zip.NewReader(bytes.NewReader([]byte(res.Body)), int64(len(res.Body)))
	if err != nil {
		t.Fatalf("not a zip: %v", err)
	}
	files := map[string]string{}
	for _, f := range book.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		_ = rc.Close()
		files[f.Name] = string(b)
	}
	for _, part := range []string{"[Content_Types].xml", "_rels/.rels", "xl/workbook.xml", "xl/_rels/workbook.xml.rels", "xl/styles.xml", "xl/worksheets/sheet1.xml"} {
		if _, ok := files[part]; !ok {
			t.Fatalf("missing %s", part)
		}
	}
	sheet := files["xl/worksheets/sheet1.xml"]
	for _, want := range []string{
		`<c r="A1" t="inlineStr" s="1"><is><t xml:space="preserve">Name</t></is></c>`, // a bold header
		`<c r="B2" s="2"><v>1234.56</v></c>`,                                          // the amount as a number Excel adds up
		`<t xml:space="preserve">=HYPERLINK(&#34;x&#34;)</t>`,                         // text, never a formula, and no CSV quote
		`<t xml:space="preserve">Wi-Fi</t>`,                                           // the option's label
		`<t xml:space="preserve">Tea &amp; &lt;milk&gt;</t>`,
		`</sheetData></worksheet>`,
	} {
		if !strings.Contains(sheet, want) {
			t.Errorf("sheet lacks %s\n%s", want, sheet)
		}
	}
	if strings.Contains(sheet, "<f>") {
		t.Error("the sheet holds a formula")
	}

	// Read as a program that did not write it does: every part to its end,
	// then the cells.
	for name, text := range files {
		dec := xml.NewDecoder(strings.NewReader(text))
		for {
			if _, err := dec.Token(); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				t.Fatalf("%s is not XML: %v", name, err)
			}
		}
	}
	var read struct {
		Rows []struct {
			Number int `xml:"r,attr"`
			Cells  []struct {
				Ref    string `xml:"r,attr"`
				Number string `xml:"v"`
				Text   string `xml:"is>t"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := xml.Unmarshal([]byte(sheet), &read); err != nil {
		t.Fatal(err)
	}
	if len(read.Rows) != 3 || read.Rows[2].Number != 3 || read.Rows[2].Cells[0].Ref != "A3" || read.Rows[2].Cells[0].Text != "Tea & <milk>" || read.Rows[2].Cells[1].Number != "3.5" {
		t.Errorf("the sheet reads as %+v", read.Rows)
	}
}
