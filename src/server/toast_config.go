package server

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"strings"
)

func runtimeCSSValues(configAccent, preferenceAccent string, duration, warningDuration int) (string, string) {
	accent := strings.TrimSpace(configAccent)
	if validAccentColor(preferenceAccent) {
		accent = strings.TrimSpace(preferenceAccent)
	}
	if !validAccentColor(accent) {
		accent = ""
	}
	if duration < 0 {
		duration = 3
	}
	if warningDuration < 0 {
		warningDuration = 5
	}
	if accent == "" && duration == 3 && warningDuration == 5 {
		return "", ""
	}

	var css strings.Builder
	css.WriteString("@layer tokens {\n")
	if accent != "" {
		dark, light, _ := accentThemeColors(accent)
		fmt.Fprintf(&css, ":root{--color-primary:%s;--color-primary-bg:%s", dark, accentWithAlpha(dark, 0.15))
		if duration != 3 || warningDuration != 5 {
			fmt.Fprintf(&css, ";--toast-duration:%ds;--toast-duration-warning:%ds", duration, warningDuration)
		}
		css.WriteString("}\n")
		fmt.Fprintf(&css, "html.theme-light{--color-primary:%s;--color-primary-bg:%s}\n", light, accentWithAlpha(light, 0.12))
		fmt.Fprintf(&css, "@media (prefers-color-scheme:light){html.theme-auto{--color-primary:%s;--color-primary-bg:%s}}\n", light, accentWithAlpha(light, 0.12))
	} else {
		fmt.Fprintf(&css, ":root{--toast-duration:%ds;--toast-duration-warning:%ds}\n", duration, warningDuration)
	}
	css.WriteString("}\n")
	content := css.String()
	digest := sha256.Sum256([]byte(content))
	return content, hex.EncodeToString(digest[:])
}

// handleRuntimeCSS generates only the accent and toast tokens configured for
// this response. Its ETag and URL stamp are derived from the generated content.
func (s *Server) handleRuntimeCSS(w http.ResponseWriter, r *http.Request) {
	duration := s.config.Server.Notifications.WebUI.Duration
	warningDuration := s.config.Server.Notifications.WebUI.WarningDuration
	content, version := runtimeCSSValues(s.config.Web.UI.Accent, resolveGeneralPrefs(r).AccentColor, duration, warningDuration)
	if content == "" {
		http.NotFound(w, r)
		return
	}
	etag := `"` + version + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", "private, no-cache")
	w.Header().Set("Content-Type", "text/css; charset=utf-8")
	if match := r.Header.Get("If-None-Match"); match == etag || match == "*" {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	_, _ = w.Write([]byte(content))
}
