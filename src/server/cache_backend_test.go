package server

import (
	"context"
	"testing"
	"time"

	"github.com/apimgr/search/src/config"
	"github.com/apimgr/search/src/search"
)

func TestDefaultCacheConfigurationCreatesProbeableMemoryBackend(t *testing.T) {
	cfg := config.DefaultServerConfig()
	if cfg.Server.Cache.Type != "memory" {
		t.Fatalf("default cache type = %q, want memory", cfg.Server.Cache.Type)
	}
	backend := newMemoryCacheBackend(cfg.Server.Cache.TTL)
	defer func() {
		if err := backend.Close(); err != nil {
			t.Errorf("close memory cache: %v", err)
		}
	}()
	resultCache := search.NewResultCache(backend, time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := resultCache.Probe(ctx); err != nil {
		t.Fatalf("default memory cache probe failed: %v", err)
	}
	if exists, err := backend.Exists(context.Background(), "healthz:probe"); err != nil {
		t.Fatalf("probe key existence check failed: %v", err)
	} else if exists {
		t.Fatal("default memory cache retains the health probe key")
	}
}
