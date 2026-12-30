package admin_test

import (
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"go.laravel.com"
	"go.laravel.com/laraveltest"

	"github.com/tungstengo/tungsten/admin"
)

// What an app writes in its .env, its deploy script and its crontab is as
// public as a Go name, but no compiler and no apidiff says when it changes.
// The tests here hold those names: a line may be added, never changed or
// taken away. What a script of the app's finds on window.Admin is held by
// ui/test/extensions.test.mjs.

// releasedEnv is every ADMIN_ variable, with a value and where it goes.
var releasedEnv = []struct {
	name, value string
	set         func(*admin.Config) any
	want        any
}{
	{"ADMIN_PATH", "/back", func(c *admin.Config) any { return c.Path }, "/back"},
	{"ADMIN_BRAND", "Acme", func(c *admin.Config) any { return c.Brand }, "Acme"},
	{"ADMIN_LOGO", "/logo.svg", func(c *admin.Config) any { return c.Logo }, "/logo.svg"},
	{"ADMIN_COLOR", "#0f766e", func(c *admin.Config) any { return c.Color }, "#0f766e"},
	{"ADMIN_LOCALE", "tr", func(c *admin.Config) any { return c.Locale }, "tr"},
	{"ADMIN_THEME", "slate", func(c *admin.Config) any { return c.Theme }, "slate"},
	{"ADMIN_DENSITY", "compact", func(c *admin.Config) any { return c.Density }, "compact"},
	{"ADMIN_EMAILS", "a@example.com,b@example.com", func(c *admin.Config) any { return c.AdminEmails }, []string{"a@example.com", "b@example.com"}},
	{"ADMIN_UPLOAD_QUOTA_MB", "7", func(c *admin.Config) any { return c.UploadQuotaMB }, 7},
	{"ADMIN_IDLE_MINUTES", "15", func(c *admin.Config) any { return c.IdleTimeout }, 15 * time.Minute},
	{"ADMIN_IMAGE_SOURCES", "https://cdn.example.com", func(c *admin.Config) any { return c.ImageSources }, []string{"https://cdn.example.com"}},
}

func TestReleasedEnvironmentVariablesAreFrozen(t *testing.T) {
	env := map[string]string{"DATABASE_URL": testDatabaseURL()}
	var held []string
	for _, v := range releasedEnv {
		env[v.name] = v.value
		held = append(held, v.name)
	}
	var got admin.Config
	laraveltest.New(t, laravel.Options{
		Drivers:  testDrivers,
		Packages: []laravel.Package{admin.New(func(c *admin.Config) { got = *c })},
	}, laraveltest.Env(env))
	for _, v := range releasedEnv {
		if set := v.set(&got); !reflect.DeepEqual(set, v.want) {
			t.Errorf("%s=%s gives %v, want %v: an app that sets it relies on it", v.name, v.value, set, v.want)
		}
	}

	source, err := os.ReadFile("admin.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, read := range regexp.MustCompile(`"(ADMIN_[A-Z_]+)"`).FindAllStringSubmatch(string(source), -1) {
		if !slices.Contains(held, read[1]) {
			t.Errorf("%s is read and not held here: add it to releasedEnv", read[1])
		}
	}
}

// releasedCommands is every command, with its argument and its flags.
var releasedCommands = map[string][]string{
	"admin:doctor":        {"--json"},
	"admin:lang":          {"LOCALE"},
	"admin:prune-uploads": nil,
	"admin:resource":      {"Model", "--models", "--out", "--force"},
	"admin:skills":        {"--dir", "--force"},
}

func TestReleasedCommandsAreFrozen(t *testing.T) {
	client := newApp(t, allow)
	listed := client.Command("list").AssertSuccessful().Stdout
	for _, name := range regexp.MustCompile(`admin:[a-z-]+`).FindAllString(listed, -1) {
		if _, ok := releasedCommands[name]; !ok {
			t.Errorf("%s is not held here: add it to releasedCommands", name)
		}
	}
	for name, takes := range releasedCommands {
		if !regexp.MustCompile(regexp.QuoteMeta(name) + `\s`).MatchString(listed) {
			t.Errorf("%s is gone: deploys and crontabs run it", name)
			continue
		}
		help := client.Command(name + " --help").AssertSuccessful().Stdout
		for _, word := range takes {
			if !strings.Contains(help, word) {
				t.Errorf("%s no longer takes %s:\n%s", name, word, help)
			}
		}
	}
}
