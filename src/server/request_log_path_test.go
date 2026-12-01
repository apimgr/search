package server

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestRequestLogPathRedactsAlertTokens(t *testing.T) {
	routes := []struct {
		path string
		want string
	}{
		{path: "/alerts/manage/alert-manage-secret", want: "/alerts/manage/{token}"},
		{path: "/api/v1/alerts/alert-rss-secret/rss", want: "/api/v1/alerts/{token}/rss"},
	}
	for _, test := range routes {
		t.Run(test.path, func(t *testing.T) {
			var loggedPath string
			router := chi.NewRouter()
			pattern := test.want
			router.Get(pattern, func(w http.ResponseWriter, r *http.Request) {
				loggedPath = requestLogPath(r)
			})
			router.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, test.path, nil))
			if loggedPath != test.want {
				t.Fatalf("requestLogPath() = %q, want %q", loggedPath, test.want)
			}
			if loggedPath == test.path {
				t.Fatalf("requestLogPath() exposed token path %q", loggedPath)
			}
		})
	}
}

func TestRequestLogPathRedactsUnmatchedPaths(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/unmatched/private-token", nil)
	if got := requestLogPath(request); got != "/<unmatched>" {
		t.Fatalf("requestLogPath() = %q, want unmatched placeholder", got)
	}
}
