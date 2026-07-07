// Package i18n provides Cartera's Spanish/English string catalogs.
package i18n

import "fmt"

const DefaultLang = "es"

var catalogs = map[string]map[string]string{
	"es": esCatalog,
	"en": enCatalog,
}

// T returns the translation of key for lang, formatting with args if given.
// Missing keys fall back to Spanish, then to the key itself, so a page
// never shows a blank string while a translation is still being written.
func T(lang, key string, args ...any) string {
	value, ok := lookup(lang, key)
	if !ok {
		value, ok = lookup(DefaultLang, key)
		if !ok {
			value = key
		}
	}
	if len(args) > 0 {
		return fmt.Sprintf(value, args...)
	}
	return value
}

func lookup(lang, key string) (string, bool) {
	cat, ok := catalogs[lang]
	if !ok {
		return "", false
	}
	value, ok := cat[key]
	return value, ok
}
