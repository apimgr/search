package i18n

import (
	"encoding/json"
	"io/fs"
	"testing"
)

func TestDurationAndSizePluralTranslations(t *testing.T) {
	manager, err := DefaultManager()
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		lang  string
		key   string
		count int
		want  string
	}{
		{"en", "plurals.duration.seconds", 1, "second"},
		{"en", "plurals.duration.seconds", 2, "seconds"},
		{"ar", "plurals.duration.seconds", 2, "ثانيتان"},
		{"ar", "plurals.duration.seconds", 3, "ثوانٍ"},
		{"fr", "plurals.size.bytes", 1, "octet"},
		{"fr", "plurals.size.bytes", 12, "octets"},
	}
	for _, test := range tests {
		if got := manager.TranslatePlural(test.lang, test.key, test.count); got != test.want {
			t.Errorf("TranslatePlural(%q,%q,%d) = %q, want %q", test.lang, test.key, test.count, got, test.want)
		}
	}
}

func TestPluralLocaleCategoryParity(t *testing.T) {
	entries, err := fs.ReadDir(LocalesFS(), "locales")
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() || entry.Name() == "meta.json" {
			continue
		}
		lang := entry.Name()[:len(entry.Name())-len(".json")]
		data, err := fs.ReadFile(LocalesFS(), "locales/"+entry.Name())
		if err != nil {
			t.Fatal(err)
		}
		var document map[string]interface{}
		if err := json.Unmarshal(data, &document); err != nil {
			t.Fatal(err)
		}
		pluralRoot, ok := document["plurals"].(map[string]interface{})
		if !ok {
			t.Errorf("%s locale has no plural messages", lang)
			continue
		}
		languageInfo, ok := Languages[lang]
		if !ok {
			t.Errorf("%s locale is missing from the language registry", lang)
			continue
		}
		for _, group := range []string{"duration", "size"} {
			messages, ok := pluralRoot[group].(map[string]interface{})
			if !ok {
				t.Errorf("%s locale is missing plurals.%s", lang, group)
				continue
			}
			for key, raw := range messages {
				forms, ok := raw.(map[string]interface{})
				if !ok {
					t.Errorf("%s plurals.%s.%s is not a category map", lang, group, key)
					continue
				}
				if _, ok := forms["other"]; !ok {
					t.Errorf("%s plurals.%s.%s has no other category", lang, group, key)
				}
				for _, category := range languageInfo.PluralCategories {
					if _, ok := forms[category]; !ok {
						t.Errorf("%s plurals.%s.%s is missing %s", lang, group, key, category)
					}
				}
				for category := range forms {
					valid := category == "zero"
					for _, required := range languageInfo.PluralCategories {
						if category == required {
							valid = true
						}
					}
					if !valid {
						t.Errorf("%s plurals.%s.%s has orphan category %s", lang, group, key, category)
					}
				}
			}
		}
	}
}
