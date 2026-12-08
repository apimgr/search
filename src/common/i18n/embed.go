package i18n

import (
	"embed"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

//go:embed locales/*.json
var localesFS embed.FS

var (
	defaultManagerOnce sync.Once
	defaultManager     *Manager
	defaultManagerErr  error
)

// DefaultManager creates a new i18n manager with embedded translations
// Uses the default supported languages and loads from embedded locales
func DefaultManager() (*Manager, error) {
	return newManagerFromFS(localesFS, "locales", "en", DefaultSupportedLanguages())
}

// NewConfiguredManager loads an operator-selected language subset after
// checking it against the one supported-language registry.
func NewConfiguredManager(defaultLang string, supported []string) (*Manager, error) {
	if len(supported) == 0 {
		supported = DefaultSupportedLanguages()
	}
	selected := make([]string, 0, len(supported))
	for _, code := range supported {
		selected = append(selected, strings.ToLower(strings.TrimSpace(code)))
	}
	if err := ValidateSupportedLanguages(selected); err != nil {
		return nil, err
	}
	defaultLang = strings.ToLower(strings.TrimSpace(defaultLang))
	if defaultLang == "" {
		defaultLang = "en"
	}
	if !containsLanguageCode(selected, defaultLang) {
		return nil, fmt.Errorf("default language %q is not enabled", defaultLang)
	}
	return newManagerFromFS(localesFS, "locales", defaultLang, selected)
}

// CachedDefaultManager returns a singleton default manager loaded from the
// embedded locale files.
func CachedDefaultManager() (*Manager, error) {
	defaultManagerOnce.Do(func() {
		defaultManager, defaultManagerErr = DefaultManager()
	})
	return defaultManager, defaultManagerErr
}

// RequestString translates a key for the current request language using the
// cached embedded locale manager.
func RequestString(r *http.Request, key string) string {
	manager, err := CachedDefaultManager()
	if err != nil || manager == nil {
		return key
	}
	return manager.T(manager.DetectLanguage(r), key)
}

// RequestLanguage returns the language selected by the embedded locale
// manager for an HTTP request.
func RequestLanguage(r *http.Request) string {
	manager, err := CachedDefaultManager()
	if err != nil || manager == nil {
		return "en"
	}
	return manager.DetectLanguage(r)
}

// RequestFormat replaces named tokens in a request-localized translation.
func RequestFormat(r *http.Request, key string, args ...interface{}) string {
	manager, err := CachedDefaultManager()
	if err != nil || manager == nil {
		return key
	}
	return manager.Tf(manager.DetectLanguage(r), key, args...)
}

// T translates a key using the cached embedded locale manager with the specified language.
// Use this for non-HTTP contexts (e.g., email notifications, scheduled tasks).
// Per AI.md PART 30: All user-facing text must use i18n keys.
func T(lang, key string) string {
	manager, err := CachedDefaultManager()
	if err != nil || manager == nil {
		return key
	}
	return manager.T(lang, key)
}

// Tf translates a key using the specified language with named literal replacements.
func Tf(lang, key string, args ...interface{}) string {
	manager, err := CachedDefaultManager()
	if err != nil || manager == nil {
		return key
	}
	return manager.Tf(lang, key, args...)
}

// TDefault translates a key using the default language.
// Use this when language preference is unknown (e.g., admin notifications).
// Per AI.md PART 30: All user-facing text must use i18n keys.
func TDefault(key string) string {
	manager, err := CachedDefaultManager()
	if err != nil || manager == nil {
		return key
	}
	return manager.T(manager.DefaultLanguage(), key)
}

// TfDefault translates a key and applies named literal replacements using the default language.
func TfDefault(key string, args ...interface{}) string {
	manager, err := CachedDefaultManager()
	if err != nil || manager == nil {
		return key
	}
	return manager.Tf(manager.DefaultLanguage(), key, args...)
}

// newManagerFromFS creates a new i18n manager from the given filesystem
// This is an internal function used by DefaultManager and for testing
func newManagerFromFS(fs embed.FS, dir, defaultLang string, supported []string) (*Manager, error) {
	m := NewManager(defaultLang, supported)
	if err := m.LoadFromFS(fs, dir); err != nil {
		return nil, err
	}
	return m, nil
}

// LocalesFS returns the embedded locales filesystem for external use
func LocalesFS() embed.FS {
	return localesFS
}
