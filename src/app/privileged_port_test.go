package app

import (
	"errors"
	"testing"
)

func TestPrivilegedPortPromptRequired(t *testing.T) {
	tests := []struct {
		name        string
		port        int
		elevated    bool
		available   bool
		interactive bool
		want        bool
	}{
		{name: "low port asks when escalation is interactive", port: 80, available: true, interactive: true, want: true},
		{name: "https port asks when escalation is interactive", port: 443, available: true, interactive: true, want: true},
		{name: "high port does not ask", port: 8080, available: true, interactive: true},
		{name: "no escalation does not ask", port: 80, interactive: true},
		{name: "noninteractive does not ask", port: 80, available: true},
		{name: "elevated does not ask", port: 80, elevated: true, available: true, interactive: true},
		{name: "unset port does not ask", available: true, interactive: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := privilegedPortPromptRequired(test.port, test.elevated, test.available, test.interactive); got != test.want {
				t.Fatalf("privilegedPortPromptRequired() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestPortPromptAccepted(t *testing.T) {
	tests := []struct {
		name     string
		response string
		readErr  error
		want     bool
	}{
		{name: "empty accepts default", response: "\n", want: true},
		{name: "yes accepts", response: "yes\n", want: true},
		{name: "case insensitive yes", response: "Y\n", want: true},
		{name: "no declines", response: "n\n"},
		{name: "other text declines", response: "later\n"},
		{name: "input failure declines", response: "y", readErr: errors.New("closed input")},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := portPromptAccepted(test.response, test.readErr); got != test.want {
				t.Fatalf("portPromptAccepted() = %t, want %t", got, test.want)
			}
		})
	}
}

func TestPrivilegedPortAndReexecArguments(t *testing.T) {
	if got := privilegedPort(8080, 443); got != 443 {
		t.Fatalf("privilegedPort(8080, 443) = %d, want 443", got)
	}
	args := []string{"--mode=production", "--port", "80,443"}
	gotArgs := privilegedPortReexecArgs(args, 80, 443)
	if len(gotArgs) != len(args) || gotArgs[2] != "80,443" {
		t.Fatalf("re-exec arguments = %#v, want original requested pair preserved", gotArgs)
	}
	gotArgs = privilegedPortReexecArgs([]string{"--mode=production"}, 80, 443)
	if len(gotArgs) != 3 || gotArgs[1] != "--port" || gotArgs[2] != "80,443" {
		t.Fatalf("re-exec arguments without explicit flag = %#v, want port pair appended", gotArgs)
	}
}
