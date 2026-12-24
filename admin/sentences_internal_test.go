package admin

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"maps"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// notTold are the answers written in English for everyone, and why.
var notTold = map[string]string{
	"Sign in to use the admin panel.":                            "the interface says its own sentence for a 401",
	"You were signed out after a while without using the panel.": "the sign-in page says it",
	"Enter your two-factor code.":                                "the sign-in page asks for it",
	"This account cannot use the admin panel.":                   "the sign-in page says it",
	"The given data was invalid.":                                "each field says what is wrong with it",
	"The admin panel is locked: set admin.Config.CanAccess.":     "for the developer",
	"The request body must be a JSON object.":                    "only a request written by hand gets it",
	"This action runs on one record at a time.":                  "only a request written by hand gets it",
	"": "nothing to say",
}

// Every sentence the server has for a user is in each language the panel
// speaks, with the same values to fill in, and none is written past tell.
func TestEverySentenceIsTranslated(t *testing.T) {
	names, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	told := map[string]bool{}
	files := token.NewFileSet()
	for _, f := range names {
		if !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(files, f.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		past := func(at token.Pos, text string) {
			if _, ok := notTold[text]; !ok {
				t.Errorf("%s: %q goes to the user in English: write it with tell, or say in notTold why not", files.Position(at), text)
			}
		}
		ast.Inspect(file, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.CallExpr:
				switch name(n.Fun) {
				case "tell":
					text, ok := literal(n.Args[1])
					if !ok {
						t.Errorf("%s: tell takes the sentence itself, for this test to find", files.Position(n.Pos()))
					}
					told[text] = true
				case "Deny":
					if text, ok := literal(n.Args[0]); ok {
						past(n.Pos(), text)
					}
				}
			case *ast.KeyValueExpr:
				if key, ok := literal(n.Key); ok && key == "message" {
					if text, ok := literal(n.Value); ok {
						past(n.Pos(), text)
					}
				}
			}
			return true
		})
	}

	values := regexp.MustCompile(`:[a-z]+`)
	for _, locale := range panelLocales {
		// pt.json, not pt_BR.json: a user in Portugal reads it as well.
		file, _, _ := strings.Cut(locale, "-")
		data, err := sentences.ReadFile("sentences/" + file + ".json")
		if err != nil {
			t.Fatal(err)
		}
		var said map[string]string
		if err := json.Unmarshal(data, &said); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		for text := range told {
			got, ok := said[text]
			if !ok {
				t.Errorf("sentences/%s.json has no %q", file, text)
				continue
			}
			if locale == "en" && got != text {
				t.Errorf("sentences/en.json says %q for %q", got, text)
			}
			if want, has := slices.Sorted(slices.Values(values.FindAllString(text, -1))), slices.Sorted(slices.Values(values.FindAllString(got, -1))); !slices.Equal(want, has) {
				t.Errorf("sentences/%s.json: %q fills in %v, not %v", file, got, has, want)
			}
		}
		for _, text := range slices.Sorted(maps.Keys(said)) {
			if !told[text] {
				t.Errorf("sentences/%s.json translates %q, which the panel no longer says", file, text)
			}
		}
		if a := answers[locale]; a.yes == "" || a.no == "" {
			t.Errorf("answers has no yes and no in %s", locale)
		}
	}
}

func name(fun ast.Expr) string {
	switch f := fun.(type) {
	case *ast.Ident:
		return f.Name
	case *ast.SelectorExpr:
		return f.Sel.Name
	}
	return ""
}

func literal(e ast.Expr) (string, bool) {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	text, err := strconv.Unquote(lit.Value)
	return text, err == nil
}
