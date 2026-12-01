package app

import (
	"testing"
	"time"
)

func TestFormatStartupUptimeUsesSharedHumanDuration(t *testing.T) {
	if got := formatStartupUptime(2*24*time.Hour + 5*time.Hour + 30*time.Minute); got != "2 days 5 hours" {
		t.Errorf("formatStartupUptime() = %q, want %q", got, "2 days 5 hours")
	}
}
