package admin

import (
	"math/rand/v2"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// manyBold is n formatting tags left open, no two alike: a parser drops
// repeats of the same one.
func manyBold(n int) string {
	var b strings.Builder
	for i := range n {
		b.WriteString("<b a" + strconv.Itoa(i) + ">")
	}
	return b.String()
}

// A few KB of rich text cannot ask for gigabytes of markup: formatting tags
// left open are opened again in every element that follows. The text stays.
func TestTangledRichTextKeepsItsTextOnly(t *testing.T) {
	for name, in := range map[string]string{
		"paragraphs":         "<p>" + manyBold(400) + "x" + strings.Repeat("<p>x &amp; <i>y</i>", 500),
		"other elements":     manyBold(400) + strings.Repeat("<li>x</li>", 500),
		"closed out of turn": strings.Repeat("<i>", 300) + strings.Repeat(manyBold(400)+strings.Repeat("</i>x", 3), 100),
		"spans":              strings.Repeat("<span>", 400) + manyBold(400) + strings.Repeat("</span>x", 400),
		"links in links":     manyBold(400) + strings.Repeat("<a href=/>x", 400),
	} {
		out := sanitizeHTML(in)
		if !strings.HasPrefix(out, "<p>x") || strings.Count(out, "<") != 2 || len(out) > len(in) {
			t.Errorf("%s: %d bytes became %d: %.80s", name, len(in), len(out), out)
		}
	}
	// Nested deeper than the parser goes, the text was lost.
	if out := sanitizeHTML(strings.Repeat("<div>", 600) + "kept &lt;b&gt;"); out != "<p>kept &lt;b&gt;</p>" {
		t.Errorf("nested too deep: %q", out)
	}
	if out := sanitizeHTML(strings.Repeat("<div>", 600)); out != "" {
		t.Errorf("no text at all: %q", out)
	}
}

// Counting costs no more than reading: for each link it looked through all
// that was open, and a cell of an import, 2 MB here, took a quarter of a
// minute.
func TestTangledReadsALongTextOnce(t *testing.T) {
	in := strings.Repeat("<b>", 200_000) + strings.Repeat("<a></a>", 200_000)
	start := time.Now()
	reopenedBy(in)
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("%d KB took %s", len(in)>>10, took)
	}
	// A link closed out of turn is no longer open, and the next is no link in
	// a link.
	for text, want := range map[string]int{
		"<b><a><a>":           2,
		"<b><a></a><a>":       0,
		"<a><b></a><a>":       2,
		"<nobr><a><nobr></b>": 5,
	} {
		if got := reopenedBy(text); got != want {
			t.Errorf("%s: %d, want %d", text, got, want)
		}
	}
}

// What people paste stays formatted, however long: a whole document in bold
// is how one word processor copies.
func TestLongRichTextKeepsItsFormatting(t *testing.T) {
	const paragraph = `<p dir="ltr"><span>One <b><i>two</i></b> <a href="https://example.com/">three</a><br>four</span></p>`
	in := `<b style="font-weight:normal" id="docs">` + strings.Repeat(paragraph, 9000) + `</b>`
	out := sanitizeHTML(in)
	if got := strings.Count(out, "<b><i>two</i></b>"); got != 9000 {
		t.Errorf("%d of 9000 paragraphs kept their formatting: %.200s", got, out)
	}
}

// tangled counts at least what the parser opens again, in whatever order the
// tags come. The parser's own bookkeeping adds a few a tag.
func TestTangledCountsWhatTheParserOpens(t *testing.T) {
	random := rand.New(rand.NewPCG(1, 2))
	tags := []string{"b", "i", "a", "code", "u", "nobr", "p", "div", "li", "span", "br", "table", "td", "h2", "blockquote", "button", "marquee"}
	for range 300 {
		var b strings.Builder
		starts, ends := 0, 0
		// A few kinds at a time, or nothing piles up.
		some := []string{tags[random.IntN(6)], tags[random.IntN(6)], tags[random.IntN(len(tags))], tags[random.IntN(len(tags))]}
		for i := range 400 {
			tag := some[random.IntN(len(some))]
			if random.IntN(3) == 0 {
				b.WriteString("</" + tag + ">")
				ends++
			} else {
				b.WriteString("<" + tag + " x" + strconv.Itoa(i) + ">")
				starts++
			}
			b.WriteString("t")
		}
		nodes, err := html.ParseFragment(strings.NewReader(b.String()), &html.Node{Type: html.ElementNode, Data: "div", DataAtom: atom.Div})
		if err != nil {
			continue // too deep, which is refused
		}
		elements := 0
		for _, n := range nodes {
			elements++
			for d := range n.Descendants() {
				if d.Type == html.ElementNode {
					elements++
				}
			}
		}
		if again, most := elements-starts, reopenedBy(b.String())+8*(starts+ends); again > most {
			t.Errorf("%v: the parser opened %d tags again, counted at most %d\n%s", some, again, most, b.String())
		}
	}
}
