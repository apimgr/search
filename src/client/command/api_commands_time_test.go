package cmd

import "testing"

func TestFormatClientDateTimeUsesSelectedLocaleAndMachineZone(t *testing.T) {
	previousLanguage := langFlag
	langFlag = "de"
	t.Cleanup(func() { langFlag = previousLanguage })
	t.Setenv("TZ", "America/Los_Angeles")

	if got, want := formatClientDateTime("2026-03-04T17:06:07Z"), "04.03.2026 09:06:07 PST"; got != want {
		t.Fatalf("formatClientDateTime() = %q, want %q", got, want)
	}
	if got := formatClientDateTime("not-a-timestamp"); got != "not-a-timestamp" {
		t.Fatalf("formatClientDateTime(invalid) = %q, want original value", got)
	}
}
