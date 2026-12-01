//go:build gui && !freebsd && !netbsd && !openbsd

package gui

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	searchapi "github.com/apimgr/search/src/api"
	"github.com/apimgr/search/src/client/api"
	"github.com/apimgr/search/src/client/surface"
)

func TestCommandMenuDescriptionIsLocalized(t *testing.T) {
	t.Setenv("SEARCH_LANG", "es")
	command := surface.Command{Path: []string{"answer"}, Description: "client.surface.command_description"}
	want := "Ejecuta el comando answer en el servidor configurado."
	if got := commandMenuDescription(command); got != want {
		t.Fatalf("commandMenuDescription() = %q, want %q", got, want)
	}
}

func TestValidateSetupConnectionChecksProvidedToken(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case searchapi.APIPrefix + "/server/healthz":
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "data": map[string]any{"version": "1.2.3"}})
		case searchapi.APIPrefix + "/server/auth/check":
			if r.Header.Get("Authorization") != "Bearer owner-token" {
				http.Error(w, `{"ok":false,"error":"UNAUTHORIZED"}`, http.StatusUnauthorized)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "data": map[string]any{"kind": "owner"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	client := api.NewClient(server.URL, "owner-token", 10)
	version, kind, err := validateSetupConnection(client, "owner-token")
	if err != nil {
		t.Fatalf("validateSetupConnection(valid token): %v", err)
	}
	if version != "1.2.3" || kind != "owner" {
		t.Fatalf("validateSetupConnection() = (%q, %q), want (1.2.3, owner)", version, kind)
	}

	client = api.NewClient(server.URL, "invalid-token", 10)
	if _, _, err := validateSetupConnection(client, "invalid-token"); err == nil {
		t.Fatal("validateSetupConnection accepted a rejected API token")
	}
}
