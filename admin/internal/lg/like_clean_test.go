package lg

import "testing"

func TestCleanText(t *testing.T) {
	for in, want := range map[string]string{"a\x00b": "ab", "\xffİzmir": "İzmir", "ok": "ok"} {
		if got := CleanText(in); got != want {
			t.Errorf("CleanText(%q) = %q, want %q", in, got, want)
		}
	}
}
