package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/apimgr/search/src/common/httputil"
	"github.com/apimgr/search/src/config"
)

func TestTrustedProxyDomainLearningAddsWildcardCORSOrigin(t *testing.T) {
	t.Setenv("DOMAIN", "")
	cfg := config.DefaultServerConfig()
	cfg.Server.CORS.AllowedOrigins = []string{"https://configured.example"}
	cfg.Server.URLDetection = config.URLDetectionConfig{
		Learning: true, MinSamples: 3, SampleWindow: "5m", LogChanges: false, LiveReload: true,
	}
	httputil.ConfigureStartupURLResolver(cfg)
	t.Cleanup(func() { httputil.ConfigureStartupURLResolver(nil) })

	for _, host := range []string{"example.com", "www.example.com", "api.example.com"} {
		request := httptest.NewRequest(http.MethodGet, "http://origin.example.com/", nil)
		request.RemoteAddr = "127.0.0.1:1234"
		request.Header.Set("X-Forwarded-Host", host)
		request.Header.Set("X-Forwarded-Proto", "https")
		httputil.GetURLVars(request)
	}

	middleware := NewMiddleware(cfg, nil)
	origins, _, _ := middleware.resolvedCORSOrigins()
	if !containsString(origins, "https://*.example.com") {
		t.Fatalf("CORS origins = %v, want learned wildcard", origins)
	}
	if !corsOriginAllowed("https://search.example.com", origins) {
		t.Fatal("learned wildcard did not authorize a matching subdomain")
	}
	if corsOriginAllowed("https://example.com", []string{"https://*.example.com"}) {
		t.Fatal("learned wildcard unexpectedly authorized the apex domain")
	}
	if corsOriginAllowed("https://attackerexample.com", []string{"https://*.example.com"}) {
		t.Fatal("learned wildcard matched a suffix without a label boundary")
	}
}
