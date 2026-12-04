package output

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"
)

type sanitizeFixture struct {
	Name       string `json:"name"`
	Message    string `json:"message"`
	TargetURL  string `json:"target_url"`
	Stack      string `json:"stack"`
	Hidden     string
	Secret     string         `json:"secret,omitempty" sensitive:"true"`
	InternalID string         `json:"internal_id,omitempty" internal:"true"`
	Debug      string         `json:"_debug,omitempty" dev_only:"true"`
	Details    map[string]any `json:"details,omitempty"`
}

func TestSanitizeJSONRedactsPrivateIPv6Address(t *testing.T) {
	encoded, err := json.Marshal(SanitizeJSON(sanitizeFixture{Name: "node fd00::42 failed"}, true))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "fd00::42") {
		t.Fatalf("sanitized response exposes private IPv6 address: %s", encoded)
	}
}

func TestSanitizeJSONTruncatesTextAtRuneBoundary(t *testing.T) {
	encoded, err := json.Marshal(SanitizeJSON(sanitizeFixture{Message: strings.Repeat("é", 201)}, true))
	if err != nil {
		t.Fatal(err)
	}
	var decoded sanitizeFixture
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(decoded.Message) || utf8.RuneCountInString(decoded.Message) != 200 {
		t.Fatalf("sanitized message runes = %d, valid = %t", utf8.RuneCountInString(decoded.Message), utf8.ValidString(decoded.Message))
	}
}

func TestSanitizeStringRedactsSensitiveURLQuery(t *testing.T) {
	if got := SanitizeString("/search?q=public&token=hidden", "url"); got != "/search?q=public" {
		t.Fatalf("sanitized URL = %q, want sensitive query removed", got)
	}
}

func TestSanitizeJSONAllowlistRedactsSensitiveValuesAndStripsProductionFields(t *testing.T) {
	fixture := sanitizeFixture{
		Name:       "host 192.168.2.4 at /root/private/file",
		TargetURL:  "https://search.example/path?token=secret&keep=1&API_KEY=secret",
		Message:    strings.Repeat("m", 220),
		Stack:      strings.Repeat("s", 2100),
		Hidden:     "must not be serialized",
		Secret:     "must not be serialized",
		InternalID: "must not be serialized",
		Debug:      "production must omit",
	}
	encoded, err := json.Marshal(SanitizeJSON(fixture, true))
	if err != nil {
		t.Fatalf("marshal sanitized response: %v", err)
	}
	value := string(encoded)
	for _, forbidden := range []string{"192.168.2.4", "/root/private/file", "token=secret", "API_KEY=secret", "must not be serialized", "production must omit"} {
		if strings.Contains(value, forbidden) {
			t.Errorf("sanitized output contains %q: %s", forbidden, value)
		}
	}
	var decoded map[string]string
	if err := json.Unmarshal(encoded, &decoded); err != nil {
		t.Fatalf("unmarshal sanitized response: %v", err)
	}
	if len(decoded["message"]) != 200 {
		t.Errorf("message length = %d, want 200", len(decoded["message"]))
	}
	if len(decoded["stack"]) != 2048 {
		t.Errorf("stack length = %d, want 2048", len(decoded["stack"]))
	}
	if !strings.Contains(decoded["target_url"], "keep=1") {
		t.Errorf("non-sensitive URL query was removed: %q", decoded["target_url"])
	}
}

func TestSanitizeJSONKeepsDevOnlyFieldOutsideProduction(t *testing.T) {
	value := SanitizeJSON(sanitizeFixture{Debug: "visible in development"}, false)
	encoded, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal development response: %v", err)
	}
	if !strings.Contains(string(encoded), "visible in development") {
		t.Fatalf("development response omitted dev-only diagnostic: %s", encoded)
	}
}

func TestSanitizeJSONRedactsInternalURLHost(t *testing.T) {
	fixture := sanitizeFixture{TargetURL: "http://db.internal:8080/path?keep=1"}
	encoded, err := json.Marshal(SanitizeJSON(fixture, true))
	if err != nil {
		t.Fatalf("marshal sanitized response: %v", err)
	}
	if strings.Contains(string(encoded), "db.internal") {
		t.Fatalf("sanitized response exposes internal host: %s", encoded)
	}
}

func TestSanitizeJSONRedactsMalformedURLCompletely(t *testing.T) {
	fixture := sanitizeFixture{TargetURL: "http://[broken?token=raw-secret"}
	encoded, err := json.Marshal(SanitizeJSON(fixture, true))
	if err != nil {
		t.Fatalf("marshal sanitized response: %v", err)
	}
	if strings.Contains(string(encoded), "raw-secret") || strings.Contains(string(encoded), "broken") {
		t.Fatalf("sanitized response exposes malformed URL input: %s", encoded)
	}
}

func TestSanitizeFieldMapDropsUnexpectedKeys(t *testing.T) {
	value := AllowFields(map[string]any{
		"status":          "healthy",
		"operator_secret": "must not serialize",
	}, "status")
	encoded, err := json.Marshal(SanitizeJSON(value, true))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "operator_secret") || strings.Contains(string(encoded), "must not serialize") {
		t.Fatalf("unexpected map field escaped allow-list: %s", encoded)
	}
	if string(encoded) != `{"status":"healthy"}` {
		t.Fatalf("encoded allow-listed object = %s", encoded)
	}
}

func TestSanitizeDetailsMapDropsUnexpectedKeys(t *testing.T) {
	type testAPIResponse struct {
		Details map[string]any `json:"details"`
	}
	fixture := testAPIResponse{Details: map[string]any{
		"field": "email", "rule": "format", "unexpected_secret": "must not serialize",
		"review": map[string]any{"type": "security", "email": "reporter@example.test", "secret": "must not serialize"},
	}}
	encoded, err := json.Marshal(SanitizeJSON(fixture, true))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "unexpected_secret") || strings.Contains(string(encoded), `"secret"`) || strings.Contains(string(encoded), "must not serialize") {
		t.Fatalf("sanitized details contain an unexpected key: %s", encoded)
	}
}

func TestSanitizeAnswerDetailsPreservesAnswerSchemaFields(t *testing.T) {
	type answerDetails struct {
		Details map[string]any `json:"details"`
	}
	fixture := answerDetails{Details: map[string]any{"record_type": "A", "address": "192.168.1.10"}}
	encoded, err := json.Marshal(SanitizeJSON(fixture, true))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"record_type":"A"`) || strings.Contains(string(encoded), "192.168.1.10") {
		t.Fatalf("answer details did not preserve safe schema fields and redact internal address: %s", encoded)
	}
}

func TestSanitizeJSONEnvelopeDropsUnexpectedTopLevelKeys(t *testing.T) {
	value := map[string]any{"ok": true, "data": map[string]string{"status": "received"}, "unexpected": "secret"}
	encoded, err := json.Marshal(SanitizeJSON(value, true))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "unexpected") || strings.Contains(string(encoded), "secret") {
		t.Fatalf("sanitized response envelope contains unexpected keys: %s", encoded)
	}
}
