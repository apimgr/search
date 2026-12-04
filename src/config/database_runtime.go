package config

import (
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/apimgr/search/src/database"
)

// DatabaseRuntimeConfig converts the configured database settings into the
// connection settings used by the server and maintenance commands.
func DatabaseRuntimeConfig(settings DatabaseDriverConfig, defaultDir string) *database.DatabaseConfig {
	driver := strings.TrimSpace(settings.Driver)
	urlValue := strings.TrimSpace(settings.URL)
	if urlValue != "" {
		if schemeDriver := databaseURLDriver(urlValue); schemeDriver != "" {
			driver = schemeDriver
		}
	}
	if driver == "" {
		driver = "sqlite"
	}
	dsn := urlValue
	if driver == "libsql" && settings.Token != "" {
		parsed, err := url.Parse(dsn)
		if err == nil {
			query := parsed.Query()
			if query.Get("authToken") == "" {
				query.Set("authToken", settings.Token)
				parsed.RawQuery = query.Encode()
				dsn = parsed.String()
			}
		}
	}
	dataDir := defaultDir
	if driver == "sqlite" && urlValue != "" {
		if parsed, err := url.Parse(urlValue); err == nil {
			switch parsed.Scheme {
			case "file":
				dsn = parsed.Path
			case "":
				dsn = urlValue
			}
		}
		if dsn != "" {
			if !filepath.IsAbs(dsn) {
				dsn = filepath.Join(defaultDir, dsn)
			}
			dataDir = filepath.Dir(dsn)
		}
	}
	pool := settings.Pool
	mirrorPath := strings.TrimSpace(settings.Cache.Path)
	if mirrorPath == "" {
		mirrorPath = filepath.Join(defaultDir, "cache.db")
	} else if !filepath.IsAbs(mirrorPath) {
		mirrorPath = filepath.Join(defaultDir, mirrorPath)
	}
	return &database.DatabaseConfig{
		Driver:             driver,
		DSN:                dsn,
		DataDir:            dataDir,
		MaxOpen:            pool.MaxOpen,
		MaxIdle:            pool.MaxIdle,
		Lifetime:           int(parseDatabasePoolDuration(pool.MaxLifetime, 5*time.Minute) / time.Second),
		IdleTime:           int(parseDatabasePoolDuration(pool.MaxIdleTime, time.Minute) / time.Second),
		MirrorPath:         mirrorPath,
		MirrorSyncInterval: parseDatabasePoolDuration(settings.Cache.SyncInterval, 30*time.Second),
		MirrorMaxAge:       parseDatabasePoolDuration(settings.Cache.MaxAge, time.Hour),
	}
}

func databaseURLDriver(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "invalid-url"
	}
	switch strings.ToLower(parsed.Scheme) {
	case "libsql", "https":
		return "libsql"
	case "file":
		return "sqlite"
	default:
		if parsed.Scheme == "" {
			if strings.Contains(raw, ";") || strings.Contains(raw, "=") {
				return "invalid-url"
			}
			return "sqlite"
		}
		return "invalid-url"
	}
}

func parseDatabasePoolDuration(raw string, fallback time.Duration) time.Duration {
	duration, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil || duration <= 0 {
		return fallback
	}
	return duration
}
