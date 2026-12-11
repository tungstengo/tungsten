package admin

import "testing"

func TestCSVSafeKeepsNumbers(t *testing.T) {
	for in, want := range map[string]string{
		"-5": "-5", "+3.2": "+3.2", "12": "12",
		"-x": "'-x", "  =1+1": "'  =1+1", "@a": "'@a", "a=b": "a=b",
	} {
		if got := csvSafe(in); got != want {
			t.Errorf("csvSafe(%q) = %q, want %q", in, got, want)
		}
	}
}
