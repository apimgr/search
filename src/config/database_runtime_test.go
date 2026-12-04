package config

import (
	"net/url"
	"path/filepath"
	"testing"
)

func TestDatabaseRuntimeConfig(t *testing.T) {
	t.Run("default sqlite", func(t *testing.T) {
		got := DatabaseRuntimeConfig(DatabaseDriverConfig{}, "/var/lib/search/db")
		if got.Driver != "sqlite" || got.DataDir != "/var/lib/search/db" || got.DSN != "" {
			t.Fatalf("DatabaseRuntimeConfig(default) = %#v", got)
		}
		if got.MirrorPath != "/var/lib/search/db/cache.db" || got.MirrorSyncInterval.String() != "30s" || got.MirrorMaxAge.String() != "1h0m0s" {
			t.Fatalf("DatabaseRuntimeConfig(default mirror) = %#v", got)
		}
	})

	t.Run("relative sqlite URL", func(t *testing.T) {
		got := DatabaseRuntimeConfig(DatabaseDriverConfig{URL: "archive/server.db"}, "/var/lib/search/db")
		wantDSN := filepath.Join("/var/lib/search/db", "archive/server.db")
		if got.Driver != "sqlite" || got.DSN != wantDSN || got.DataDir != filepath.Dir(wantDSN) {
			t.Fatalf("DatabaseRuntimeConfig(relative sqlite) = %#v, want DSN %q", got, wantDSN)
		}
	})

	t.Run("file sqlite URL", func(t *testing.T) {
		got := DatabaseRuntimeConfig(DatabaseDriverConfig{URL: "file:/srv/search/server.db"}, "/var/lib/search/db")
		if got.Driver != "sqlite" || got.DSN != "/srv/search/server.db" || got.DataDir != "/srv/search" {
			t.Fatalf("DatabaseRuntimeConfig(file sqlite) = %#v", got)
		}
	})

	t.Run("libsql URL adds separate token", func(t *testing.T) {
		got := DatabaseRuntimeConfig(DatabaseDriverConfig{URL: "libsql://db.example.test", Token: "test-token"}, "/var/lib/search/db")
		parsed, err := url.Parse(got.DSN)
		if err != nil {
			t.Fatalf("parse DSN: %v", err)
		}
		if got.Driver != "libsql" || parsed.Query().Get("authToken") != "test-token" {
			t.Fatalf("DatabaseRuntimeConfig(libsql) = %#v", got)
		}
	})

	t.Run("explicit query token is preserved", func(t *testing.T) {
		got := DatabaseRuntimeConfig(DatabaseDriverConfig{URL: "libsql://db.example.test?authToken=url-token", Token: "config-token"}, "/var/lib/search/db")
		parsed, err := url.Parse(got.DSN)
		if err != nil {
			t.Fatalf("parse DSN: %v", err)
		}
		if parsed.Query().Get("authToken") != "url-token" {
			t.Fatalf("authToken = %q, want URL token", parsed.Query().Get("authToken"))
		}
	})

	t.Run("remote mirror configuration", func(t *testing.T) {
		got := DatabaseRuntimeConfig(DatabaseDriverConfig{
			URL: "libsql://db.example.test",
			Cache: DatabaseMirrorConfig{
				Path:         "mirror/cache.db",
				SyncInterval: "45s",
				MaxAge:       "2h",
			},
		}, "/var/lib/search/db")
		if got.MirrorPath != filepath.Join("/var/lib/search/db", "mirror/cache.db") || got.MirrorSyncInterval.String() != "45s" || got.MirrorMaxAge.String() != "2h0m0s" {
			t.Fatalf("DatabaseRuntimeConfig(remote mirror) = %#v", got)
		}
	})
}
