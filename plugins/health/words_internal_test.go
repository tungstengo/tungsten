package health

import (
	"testing"
	"time"
)

// A quick query reads "under a millisecond", not "0s"; one CPU is singular.
func TestWords(t *testing.T) {
	for d, want := range map[time.Duration]string{300 * time.Microsecond: "under a millisecond", 12400 * time.Microsecond: "12ms"} {
		if got := queryTime(d); got != want {
			t.Errorf("queryTime(%v) = %q, want %q", d, got, want)
		}
	}
	if cpus(1) != "1 CPU" || cpus(8) != "8 CPUs" {
		t.Errorf("cpus: %q, %q", cpus(1), cpus(8))
	}
}
