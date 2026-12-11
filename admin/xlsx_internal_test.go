package admin

import (
	"strings"
	"testing"
	"time"
)

func TestExcelHelpers(t *testing.T) {
	for i, want := range map[int]string{0: "A", 25: "Z", 26: "AA", 51: "AZ", 52: "BA", 701: "ZZ", 702: "AAA"} {
		if got := columnLetters(i); got != want {
			t.Errorf("columnLetters(%d) = %s, want %s", i, got, want)
		}
	}
	// Excel's own serials: 2026-12-06 is 46362, noon is half a day.
	if got := excelDate(time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)); got != 46362.5 {
		t.Errorf("excelDate = %v, want 46362.5", got)
	}
	if got := sheetTitle("Companies: [all] / 2026 and a very long name beyond"); got != "Companies- -all- - 2026 and a v" {
		t.Errorf("sheetTitle = %q", got)
	}
	if got := xmlText("a\x00b\x1fc<"); got != "abc&lt;" {
		t.Errorf("xmlText = %q", got)
	}
}

func TestCellTextFitsACell(t *testing.T) {
	if got := cellText("short"); got != "short" {
		t.Fatalf("cellText(short) = %q", got)
	}
	long := strings.Repeat("ab", 20000)
	got := cellText(long)
	if n := len([]rune(got)); n != maxCellText || !strings.HasSuffix(got, "…") {
		t.Fatalf("cut to %d characters, ending %q", n, got[len(got)-4:])
	}
}
