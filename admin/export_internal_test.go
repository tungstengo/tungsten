package admin

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tungstengo/tungsten/admin/internal/def"
)

func TestCSVSafeKeepsNumbers(t *testing.T) {
	for in, want := range map[string]string{
		"-5": "-5", "+3.2": "+3.2", "12": "12",
		"-x": "'-x", "  =1+1": "'  =1+1", "@a": "'@a", "a=b": "a=b",
		"\n=1+1": "\n'=1+1", "\r\n=1": "'\r\n'=1", "\t=1": "'\t'=1", "\v=1": "'\v=1", "\u00a0=1": "'\u00a0=1", "\ufeff=1": "'\ufeff=1", "\u200b=1": "'\u200b=1",
		"\uff1d1+1": "'\uff1d1+1", "\nHello": "\nHello", "": "", " ": " ",
		// Where semicolons part the cells, each of these starts one.
		"Ada;=cmd|' /C calc'!A0;Ltd": "Ada;'=cmd|' /C calc'!A0;Ltd", "Ada; @a": "Ada;' @a", "a\n+b\r-c": "a\n'+b\r'-c",
		"a;-5;+3.2; -1": "a;-5;+3.2; -1", "Mon: 9; Tue: 10": "Mon: 9; Tue: 10", ";;=": ";;'=",
		// A quote somebody typed there gets a mark of its own, so it stays.
		"'-5": "''-5", "'@Ada": "''@Ada", "Ada;'=1": "Ada;''=1", "'\t=1": "''\t'=1",
		"'tis": "'tis", "O'Neil": "O'Neil", "'": "'", "'90s; '5": "'90s; '5",
	} {
		if got := csvSafe(in); got != want {
			t.Errorf("csvSafe(%q) = %q, want %q", in, got, want)
		}
		if got := csvPlain(want); got != in {
			t.Errorf("csvPlain(%q) = %q, want %q", want, got, in)
		}
	}
}

// Whatever is typed is read back as it was, and no cell a spreadsheet makes
// of it is a formula: every text of up to five of these characters.
func TestCSVSafeReadsBack(t *testing.T) {
	signs := []string{"'", "-", "=", "5", "a", " ", ";", "\t", "\r", "\n"}
	texts, longest := []string{""}, 0
	for range 5 {
		from := longest
		longest = len(texts)
		for _, text := range texts[from:longest] {
			for _, sign := range signs {
				texts = append(texts, text+sign)
			}
		}
	}
	wrong := 0
	for _, in := range texts {
		out := csvSafe(in)
		if got := csvPlain(out); got != in {
			wrong++
			t.Errorf("csvPlain(csvSafe(%q)) = %q, by way of %q", in, got, out)
		}
		for _, cell := range strings.FieldsFunc(out, func(c rune) bool { return strings.ContainsRune(";\t\r\n", c) }) {
			_, err := strconv.ParseFloat(strings.TrimSpace(cell), 64)
			if first := strings.TrimSpace(cell); err != nil && first != "" && strings.ContainsAny(first[:1], "-=") {
				wrong++
				t.Errorf("csvSafe(%q) = %q, where %q is a formula", in, out, cell)
			}
		}
		if wrong > 9 {
			t.Fatal("and more")
		}
	}
}

// What a pair's own marks would part is written as it is stored.
func TestKeyValueCells(t *testing.T) {
	for in, want := range map[string]string{
		`[{"key":"Monday","value":"09:00-18:00"},{"key":"Tuesday","value":"closed"}]`: "Monday: 09:00-18:00; Tuesday: closed",
		`[{"key":"Monday","value":"09:00-12:00; 13:00-18:00"}]`:                       `[{"key":"Monday","value":"09:00-12:00; 13:00-18:00"}]`,
		`[{"key":"12:30","value":"lunch"}]`:                                           `[{"key":"12:30","value":"lunch"}]`,
		`[{"key":"[a]","value":"b"}]`:                                                 `[{"key":"[a]","value":"b"}]`,
	} {
		if got := keyValueText(in); got != want {
			t.Errorf("keyValueText(%s) = %s, want %s", in, got, want)
		}
	}
}

// Whether a date column holds dates or times is the column's to say, not
// the value's: midnight UTC in a column of times is written in the viewer's
// zone, and a date in a column of dates stays that day.
func TestExportDatesAndTimes(t *testing.T) {
	istanbul := time.FixedZone("+03:00", 3*60*60)
	midnight := time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC)
	table := []def.Column{{Type: "date", Name: "at"}, {Type: "date", Name: "on"}}
	row := map[string]any{"at": localTime(midnight, istanbul, false), "on": localTime(&midnight, istanbul, true)}

	text := exportRow(table, row, nil, nil, istanbul)
	if text[0] != "2026-06-02 03:00" || text[1] != "2026-06-02" {
		t.Errorf("csv cells = %q, want the time in +03:00 and the date as it is", text)
	}
	cells := xlsxCells(table, text, row)
	if cells[0].Style != xlsxDateTime || cells[1].Style != xlsxDate {
		t.Errorf("xlsx styles = %d, %d; want a date and time, then a date", cells[0].Style, cells[1].Style)
	}
	if day := excelDate(midnight); cells[1].Number == nil || *cells[1].Number != day || *cells[0].Number != day+3.0/24 {
		t.Errorf("xlsx serials = %v, %v; want %v and %v", *cells[0].Number, *cells[1].Number, day+3.0/24, day)
	}
	// A time at midnight in the viewer's zone is still a time.
	local := time.Date(2026, 6, 2, 0, 0, 0, 0, istanbul)
	if got := exportRow(table[:1], map[string]any{"at": localTime(local, istanbul, false)}, nil, nil, istanbul); got[0] != "2026-06-02 00:00" {
		t.Errorf("local midnight = %q", got[0])
	}
	if got := xlsxCells(table[:1], []string{""}, map[string]any{"at": localTime(local, istanbul, false)}); got[0].Style != xlsxDateTime {
		t.Errorf("local midnight's xlsx style = %d, want a date and time", got[0].Style)
	}
}
