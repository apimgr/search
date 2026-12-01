package config

import "testing"

// TestSetBaseURLOverride verifies SetBaseURLOverride stores and GetBaseURL retrieves it.
func TestSetBaseURLOverride(t *testing.T) {
	tests := []struct {
		name    string
		baseURL string
		want    string
	}{
		{"custom prefix", "/search", "/search"},
		{"nested path", "/app/search", "/app/search"},
		{"root", "/", "/"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			SetBaseURLOverride(tt.baseURL)
			defer SetBaseURLOverride("")

			got := GetBaseURL()
			if got != tt.want {
				t.Errorf("GetBaseURL() after SetBaseURLOverride(%q) = %q, want %q", tt.baseURL, got, tt.want)
			}
		})
	}
}

// TestGetBaseURLDefaultIsSlash verifies the default return value is "/".
func TestGetBaseURLDefaultIsSlash(t *testing.T) {
	SetBaseURLOverride("")

	got := GetBaseURL()
	if got != "/" {
		t.Errorf("GetBaseURL() default = %q, want '/'", got)
	}
}
