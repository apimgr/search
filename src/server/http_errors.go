package server

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"

	"github.com/apimgr/search/src/common/i18n"
	"github.com/apimgr/search/src/common/output"
	"github.com/apimgr/search/src/mode"
)

type debugErrorContextKey struct{}

func withErrorDebugContext(r *http.Request, values map[string]any) *http.Request {
	if r == nil || len(values) == 0 {
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), debugErrorContextKey{}, values))
}

// localizedHTTPError writes a canonical JSON error response with the given HTTP status code.
// Per AI.md PART 9: error field is a machine-readable code; message is the localized string.
// The optional details field is omitted when the response has no structured context.
func localizedHTTPError(w http.ResponseWriter, r *http.Request, status int, key string, args ...interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	body := struct {
		OK      bool              `json:"ok"`
		Error   string            `json:"error"`
		Message string            `json:"message"`
		Details map[string]string `json:"details,omitempty"`
		Debug   map[string]any    `json:"_debug,omitempty" dev_only:"true"`
	}{
		OK:      false,
		Error:   mapHTTPStatusToCode(status),
		Message: i18n.RequestString(r, key, args...),
		Details: map[string]string{},
	}
	if mode.IsDebugEnabled() {
		body.Debug = map[string]any{"error_code": body.Error, "http_status": status}
		if r != nil {
			if values, ok := r.Context().Value(debugErrorContextKey{}).(map[string]any); ok {
				for key, value := range values {
					body.Debug[key] = value
				}
			}
		}
	}
	bodyValue := output.SanitizeJSON(body, mode.IsAppModeProd())
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(bodyValue); err != nil {
		slog.Debug("failed to encode HTTP error response", "error", err)
	}
}

func localizedTextHTTPError(w http.ResponseWriter, r *http.Request, status int, key string, args ...interface{}) {
	http.Error(w, i18n.RequestString(r, key, args...), status)
}
