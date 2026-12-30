package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// moduleDocsDir is where the panel's module carries its docs, so that an AI
// agent, or anyone offline, reads the pages of the version it installed:
// go list -m -f '{{.Dir}}' github.com/tungstengo/tungsten/admin, then docs/.
const moduleDocsDir = "../admin/docs"

// The links a page makes, rewritten for reading the files where they lie:
// another page's address becomes its file, and what else the site has, such
// as an image or the changelog, its address there.
var (
	rePageLink = regexp.MustCompile(`\]\(\.\./([a-z0-9-]+)/(#[^)]*)?\)`)
	reSiteRoot = regexp.MustCompile(`(src="|\]\()/([a-z])`)
)

// moduleDocs is the docs as the panel's module carries them: a README.md
// with the pages in order, then <slug>.md for each page about the panel.
// parity's pages stay on the site.
func (set *docSet) moduleDocs() map[string]string {
	out := map[string]string{}
	var index strings.Builder
	index.WriteString("# Tungsten documentation\n\n")
	index.WriteString("The docs of the admin panel for Laravel for Go, for the version of `" + modulePath() + "/admin` this folder came with. " +
		"They are the pages of " + SiteURL + "/docs/, one file each. Laravel for Go is not Laravel PHP: never guess its APIs from PHP.\n\n" +
		"Generated from the site's sources (`site/docs`) by `go run . module-docs` in `site/`; do not edit these files.\n")
	// A link to a page the module carries stays in the folder; one to a
	// page it leaves out, parity's, goes to the site.
	carried := map[string]bool{}
	for _, sec := range set.Sections {
		for _, p := range sec.Pages {
			carried[p.Slug] = sec.Title != "Parity"
		}
	}
	for _, sec := range set.Sections {
		if sec.Title == "Parity" {
			continue
		}
		index.WriteString("\n## " + sec.Title + "\n\n")
		for _, p := range sec.Pages {
			index.WriteString("- [" + p.Title + "](" + p.Slug + ".md)")
			if s := firstSentence(p.Source); s != "" {
				index.WriteString(": " + s)
			}
			index.WriteString("\n")
			out[p.Slug+".md"] = moduleDoc(p.Source, carried)
		}
	}
	out["README.md"] = index.String()
	return out
}

func moduleDoc(src string, carried map[string]bool) string {
	src = rePageLink.ReplaceAllStringFunc(src, func(m string) string {
		parts := rePageLink.FindStringSubmatch(m)
		if carried[parts[1]] {
			return "](" + parts[1] + ".md" + parts[2] + ")"
		}
		return "](" + SiteURL + "/docs/" + parts[1] + "/" + parts[2] + ")"
	})
	src = reSiteRoot.ReplaceAllString(src, "${1}"+SiteURL+"/${2}")
	return strings.TrimSpace(src) + "\n"
}

// writeModuleDocs replaces the Markdown files in dir with the module's docs;
// its other files, the README's GIF and the theme screenshots, stay.
func writeModuleDocs(set *docSet, dir string) error {
	old, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return err
	}
	files := set.moduleDocs()
	for _, f := range old {
		if _, ok := files[filepath.Base(f)]; !ok {
			if err := os.Remove(f); err != nil {
				return err
			}
		}
	}
	names := make([]string, 0, len(files))
	for name := range files {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(files[name]), 0o644); err != nil {
			return fmt.Errorf("module docs: %w", err)
		}
	}
	return nil
}
