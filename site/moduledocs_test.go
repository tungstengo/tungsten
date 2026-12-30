package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The panel's module carries the docs of its own version: the files in
// admin/docs are what module-docs writes from site/docs, page for page.
func TestModuleDocsAreCurrent(t *testing.T) {
	s, err := load()
	if err != nil {
		t.Fatal(err)
	}
	want := s.docs.moduleDocs()
	for name, body := range want {
		got, err := os.ReadFile(filepath.Join(moduleDocsDir, name))
		if err != nil || strings.ReplaceAll(string(got), "\r\n", "\n") != body {
			t.Errorf("admin/docs/%s is not what site/docs makes of it: run `go run . module-docs` in site/ (%v)", name, err)
		}
	}
	have, err := filepath.Glob(filepath.Join(moduleDocsDir, "*.md"))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range have {
		if _, ok := want[filepath.Base(f)]; !ok {
			t.Errorf("admin/docs/%s is no page of the docs: run `go run . module-docs` in site/", filepath.Base(f))
		}
	}
	// What an agent reads offline links to other files, never to the site's
	// relative addresses, and shows the site's images.
	for name, body := range want {
		if strings.Contains(body, "](../") || strings.Contains(body, `"/static/`) || strings.Contains(body, "](/") {
			t.Errorf("%s keeps a link for the site", name)
		}
	}
	if _, ok := want["parity.md"]; ok {
		t.Error("parity's pages went into the panel's module")
	}
}
