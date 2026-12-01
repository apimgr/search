package config

import "testing"

func TestResolveHelpContent(t *testing.T) {
	tests := []struct {
		name     string
		value    any
		language string
		want     string
		ok       bool
	}{
		{name: "single body", value: "# Help", language: "en", want: "# Help", ok: true},
		{name: "exact language", value: map[string]any{"fr": "# Aide", "default": "# Help"}, language: "fr", want: "# Aide", ok: true},
		{name: "default language fallback", value: map[string]any{"default": "# Help"}, language: "fr", want: "# Help", ok: true},
		{name: "no matching or default body", value: map[string]any{"fr": "# Aide"}, language: "es", ok: false},
		{name: "unsupported value", value: 12, language: "en", ok: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, ok := ResolveHelpContent(test.value, test.language)
			if got != test.want || ok != test.ok {
				t.Fatalf("ResolveHelpContent() = %q, %t; want %q, %t", got, ok, test.want, test.ok)
			}
		})
	}
}

func TestValidateAndApplyDefaultsRejectsInvalidHelpContent(t *testing.T) {
	cfg := DefaultServerConfig()
	cfg.Server.Pages.Help.Content = map[string]any{"not-a-language": "# Content"}
	warnings := cfg.ValidateAndApplyDefaults()
	if cfg.Server.Pages.Help.Content != "" {
		t.Fatalf("invalid content = %#v, want built-in fallback", cfg.Server.Pages.Help.Content)
	}
	for _, warning := range warnings {
		if warning.Field == "server.pages.help.content" {
			return
		}
	}
	t.Fatal("invalid help content did not produce a validation warning")
}
