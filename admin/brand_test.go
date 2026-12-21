package admin_test

import (
	"testing"

	"go.laravel.com/laraveltest"
)

func TestShellCarriesTheBrand(t *testing.T) {
	client := newApp(t, allow, laraveltest.Env(map[string]string{"ADMIN_COLOR": "#0E7C66", "ADMIN_LOGO": "/brand/logo.svg"}))

	client.Get("/admin").AssertOK().
		AssertSee("--color-accent:light-dark(#0e7c66,color-mix(in oklab,#0e7c66 62%,#ffffff))").
		AssertSee(`data-logo="/brand/logo.svg"`)
}

func TestShellWithoutBrandKeepsDefaults(t *testing.T) {
	client := newApp(t, allow)

	client.Get("/admin").AssertOK().AssertDontSee("--color-accent").AssertDontSee("data-logo")
}

func TestShellLanguageDefaultsToEnglish(t *testing.T) {
	newApp(t, allow).Get("/admin").AssertOK().AssertSee(`<html lang="en" dir="ltr" data-theme="classic" data-density="comfortable"`).AssertSee(`data-locale="en"`)
	newApp(t, allow, laraveltest.Env(map[string]string{"ADMIN_LOCALE": "tr"})).Get("/admin").AssertOK().
		AssertSee(`<html lang="tr"`).AssertSee(`data-locale="tr"`)
	newApp(t, allow, laraveltest.Env(map[string]string{"ADMIN_LOCALE": "pt-BR"})).Get("/admin").AssertOK().
		AssertSee(`<html lang="pt-BR" dir="ltr"`).AssertSee(`data-locale="pt-BR"`)
	newApp(t, allow, laraveltest.Env(map[string]string{"ADMIN_LOCALE": "ar"})).Get("/admin").AssertOK().
		AssertSee(`<html lang="ar" dir="rtl"`)
}
