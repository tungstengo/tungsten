package admin_test

import (
	"regexp"
	"strings"
	"testing"

	"go.laravel.com/laraveltest"
)

func TestShellHasAStrictContentSecurityPolicy(t *testing.T) {
	client := extensionsApp(t)
	resp := client.Get("/admin").AssertOK()
	csp := resp.Header.Get("Content-Security-Policy")
	nonce := regexp.MustCompile(`'nonce-([A-Z0-9]+)'`).FindStringSubmatch(csp)
	if nonce == nil {
		t.Fatalf("no nonce in the policy: %q", csp)
	}
	for _, want := range []string{
		"default-src 'self'",
		"script-src 'self' 'nonce-" + nonce[1] + "' https://cdn.example.com/map.js;",
		"frame-src 'none'",
		"object-src 'none'",
		"base-uri 'none'",
		"frame-ancestors 'self'",
	} {
		if !strings.Contains(csp, want) {
			t.Errorf("policy %q lacks %q", csp, want)
		}
	}
	if strings.Contains(csp, "unsafe-inline") || strings.Contains(csp, "unsafe-eval") {
		t.Errorf("policy allows inline code: %q", csp)
	}
	// Every script tag carries the nonce; none runs without it.
	if tags, signed := strings.Count(resp.Body, "<script"), strings.Count(resp.Body, `nonce="`+nonce[1]+`"`); tags != signed || tags != 4 { // one more for the theme pick applied before paint
		t.Errorf("%d script tags, %d with the nonce", tags, signed)
	}

	// A new nonce for every page.
	again := client.Get("/admin").Header.Get("Content-Security-Policy")
	if again == csp {
		t.Error("the nonce did not change between requests")
	}
}

func TestBrandStyleCarriesTheNonce(t *testing.T) {
	client := newApp(t, allow, laraveltest.Env(map[string]string{"ADMIN_COLOR": "#0e7c66"}))
	resp := client.Get("/admin").AssertOK()
	nonce := regexp.MustCompile(`'nonce-([A-Z0-9]+)'`).FindStringSubmatch(resp.Header.Get("Content-Security-Policy"))
	if nonce == nil || !strings.Contains(resp.Body, `<style nonce="`+nonce[1]+`">`) {
		t.Errorf("the brand style has no nonce: %s", resp.Body)
	}
}

func TestPanelResponsesCarrySecurityHeaders(t *testing.T) {
	client := newApp(t, allow)
	for _, url := range []string{"/admin", "/admin/login", "/admin/api/schema"} {
		h := client.Get(url).Header
		if h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Frame-Options") != "SAMEORIGIN" || h.Get("Referrer-Policy") != "same-origin" {
			t.Errorf("%s: headers %v", url, h)
		}
	}
	for _, url := range []string{"/admin/api/schema", "/admin", "/admin/r/companies"} {
		if got := client.Get(url).Header.Get("Cache-Control"); got != "no-store" {
			t.Errorf("%s Cache-Control = %q, want no-store", url, got)
		}
	}
}
