package urlutil

import (
	"net/url"
	"testing"
)

func TestBuildAPIURLEncodesPathAndQueryInputs(t *testing.T) {
	got := BuildAPIURL("https://api.example.test/base/", "/api/v1/items/{id}?existing=yes", map[string]string{
		"id": "one/two ?&=#%+",
	}, map[string]string{
		"q": "tea & coffee + 50%",
	})
	parsed, err := url.Parse(got)
	if err != nil {
		t.Fatalf("BuildAPIURL() returned an invalid URL %q: %v", got, err)
	}
	if want := "/base/api/v1/items/one%2Ftwo%20%3F%26%3D%23%25%2B"; parsed.EscapedPath() != want {
		t.Errorf("escaped path = %q, want %q", parsed.EscapedPath(), want)
	}
	query := parsed.Query()
	if query.Get("existing") != "yes" || query.Get("q") != "tea & coffee + 50%" {
		t.Errorf("query = %#v, want existing=yes and original q value", query)
	}
}

func TestBuildAPIURLRejectsAbsoluteRequestPaths(t *testing.T) {
	if got := BuildAPIURL("https://api.example.test", "https://attacker.example/path", nil, nil); got != "" {
		t.Fatalf("BuildAPIURL() = %q, want empty for an absolute request path", got)
	}
}

func TestEncodeHelpers(t *testing.T) {
	if got := EncodePathSegment("a+b/c"); got != "a%2Bb%2Fc" {
		t.Errorf("EncodePathSegment() = %q, want %q", got, "a%2Bb%2Fc")
	}
	if got := EncodeQueryValue("a+b c"); got != "a%2Bb+c" {
		t.Errorf("EncodeQueryValue() = %q, want %q", got, "a%2Bb+c")
	}
	if got := BuildQueryString(map[string]string{"q": "a&b", "page": "1"}); got != "page=1&q=a%26b" {
		t.Errorf("BuildQueryString() = %q, want %q", got, "page=1&q=a%26b")
	}
}
