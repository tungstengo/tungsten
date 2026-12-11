package admin

import "testing"

func TestCheckBrand(t *testing.T) {
	tests := []struct {
		cfg  Config
		fine bool
	}{
		{Config{Locale: "de"}, false},
		{Config{Locale: "auto"}, true},
		{Config{}, true},
		{Config{Color: "#0e7c66", Logo: "/brand/logo.svg", LogoDark: "https://cdn.example.com/l.svg", Favicon: "/favicon.png"}, true},
		{Config{Color: "teal"}, false},
		{Config{Color: "#0e7c6"}, false},
		{Config{Color: "#0e7c66;}body{display:none"}, false},
		{Config{Logo: "javascript:alert(1)"}, false},
		{Config{Logo: "//evil.example/logo.svg"}, false},
		{Config{Favicon: "logo.svg"}, false},
		{Config{Scripts: []string{"/admin/extensions.js", "https://cdn.example.com/x.js"}}, true},
		{Config{Scripts: []string{"http://cdn.example.com/x.js"}}, false},
		{Config{Scripts: []string{"//cdn.example.com/x.js"}}, false},
		{Config{Scripts: []string{"javascript:alert(1)"}}, false},
		{Config{Scripts: []string{"extensions.js"}}, false},
	}
	for _, tt := range tests {
		if tt.cfg.Locale == "" {
			tt.cfg.Locale = "en"
		}
		err := (&Panel{cfg: tt.cfg}).checkBrand()
		if (err == nil) != tt.fine {
			t.Errorf("checkBrand(%+v) = %v, want fine=%v", tt.cfg, err, tt.fine)
		}
	}
}
