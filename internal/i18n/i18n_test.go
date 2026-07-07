package i18n

import "testing"

func TestTKnownKeys(t *testing.T) {
	if got := T("es", "nav.panel"); got != "Panel" {
		t.Errorf("T(es, nav.panel) = %q, want %q", got, "Panel")
	}
	if got := T("en", "nav.panel"); got != "Dashboard" {
		t.Errorf("T(en, nav.panel) = %q, want %q", got, "Dashboard")
	}
}

func TestTUnknownLangFallsBackToSpanish(t *testing.T) {
	if got := T("fr", "nav.panel"); got != "Panel" {
		t.Errorf("T(fr, nav.panel) = %q, want Spanish fallback %q", got, "Panel")
	}
}

func TestTUnknownKeyReturnsKeyItself(t *testing.T) {
	if got := T("es", "does.not.exist"); got != "does.not.exist" {
		t.Errorf("T(es, does.not.exist) = %q, want key echoed back", got)
	}
}

func TestTWithArgs(t *testing.T) {
	catalogs["es"]["greeting.test"] = "Hola %s"
	defer delete(catalogs["es"], "greeting.test")

	if got := T("es", "greeting.test", "Mundo"); got != "Hola Mundo" {
		t.Errorf("T with args = %q, want %q", got, "Hola Mundo")
	}
}
