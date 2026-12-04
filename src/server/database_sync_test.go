package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDatabaseSyncBlocksDatabaseWritesButAllowsCookiePreferences(t *testing.T) {
	tests := []struct {
		method string
		path   string
		block  bool
	}{
		{method: http.MethodGet, path: "/server/preferences", block: false},
		{method: http.MethodPost, path: "/server/preferences", block: false},
		{method: http.MethodPost, path: "/server/preferences/widgets", block: false},
		{method: http.MethodPost, path: "/server/preferences/sync", block: false},
		{method: http.MethodPost, path: "/server/consent", block: false},
		{method: http.MethodPost, path: "/server/ccpa", block: false},
		{method: http.MethodPost, path: "/api/v1/server/preferences", block: false},
		{method: http.MethodPost, path: "/server/preferences/tokens", block: true},
		{method: http.MethodDelete, path: "/server/preferences", block: true},
		{method: http.MethodPost, path: "/api/v1/server/alerts", block: true},
	}
	for _, test := range tests {
		t.Run(test.method+" "+test.path, func(t *testing.T) {
			request := httptest.NewRequest(test.method, test.path, nil)
			if got := shouldBlockDuringDatabaseSync(request); got != test.block {
				t.Errorf("shouldBlockDuringDatabaseSync() = %t, want %t", got, test.block)
			}
		})
	}
}

func TestDatabaseSyncMiddlewareAllowsCookieSavesAndRejectsDatabaseWrites(t *testing.T) {
	server := &Server{}
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	handler := databaseSyncMiddlewareFor(server, next, func() bool { return true })

	preferenceSave := httptest.NewRequest(http.MethodPost, "/server/preferences", nil)
	preferenceResponse := httptest.NewRecorder()
	handler.ServeHTTP(preferenceResponse, preferenceSave)
	if preferenceResponse.Code != http.StatusNoContent {
		t.Fatalf("preferences save status = %d, want %d", preferenceResponse.Code, http.StatusNoContent)
	}

	databaseWrite := httptest.NewRequest(http.MethodPost, "/api/v1/server/alerts", nil)
	databaseWrite.Header.Set("Accept", "application/json")
	databaseResponse := httptest.NewRecorder()
	handler.ServeHTTP(databaseResponse, databaseWrite)
	if databaseResponse.Code != http.StatusServiceUnavailable {
		t.Fatalf("database write status = %d, want %d", databaseResponse.Code, http.StatusServiceUnavailable)
	}
	if databaseResponse.Header().Get("Retry-After") != "5" || !strings.Contains(databaseResponse.Body.String(), `"database_sync"`) {
		t.Fatalf("database sync response headers/body = %#v / %q", databaseResponse.Header(), databaseResponse.Body.String())
	}
}
