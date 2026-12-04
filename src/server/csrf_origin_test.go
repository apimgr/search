package server

import (
	"net/http"
	"testing"
)

func TestCSRFOriginMatchesLoopbackRequest(t *testing.T) {
	t.Setenv("DOMAIN", "")
	tests := []struct {
		name       string
		remoteAddr string
		host       string
		origin     string
		fetchSite  string
		want       bool
	}{
		{
			name:       "IPv4 loopback same origin",
			remoteAddr: "127.0.0.1:54321",
			host:       "127.0.0.1:8080",
			origin:     "http://127.0.0.1:8080",
			fetchSite:  "same-origin",
			want:       true,
		},
		{
			name:       "IPv6 loopback same origin",
			remoteAddr: "[::1]:54321",
			host:       "[::1]:8080",
			origin:     "http://[::1]:8080",
			fetchSite:  "same-origin",
			want:       true,
		},
		{
			name:       "different origin",
			remoteAddr: "127.0.0.1:54321",
			host:       "127.0.0.1:8080",
			origin:     "http://attacker.example",
			fetchSite:  "same-origin",
			want:       false,
		},
		{
			name:       "remote peer cannot claim loopback origin",
			remoteAddr: "203.0.113.10:54321",
			host:       "127.0.0.1:8080",
			origin:     "http://127.0.0.1:8080",
			fetchSite:  "same-origin",
			want:       false,
		},
		{
			name:       "untrusted fetch site",
			remoteAddr: "127.0.0.1:54321",
			host:       "localhost:8080",
			origin:     "http://localhost:8080",
			fetchSite:  "cross-site",
			want:       false,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			request, err := http.NewRequest(http.MethodPost, "http://"+test.host+"/server/preferences", nil)
			if err != nil {
				t.Fatal(err)
			}
			request.RemoteAddr = test.remoteAddr
			request.Header.Set("Origin", test.origin)
			request.Header.Set("Sec-Fetch-Site", test.fetchSite)
			if got := csrfOriginMatchesRequest(request); got != test.want {
				t.Fatalf("csrfOriginMatchesRequest() = %t, want %t", got, test.want)
			}
		})
	}
}
