package cmd

import "testing"

func TestShouldPage(t *testing.T) {
	tests := []struct {
		name        string
		mode        string
		lines       int
		height      int
		interactive bool
		want        bool
	}{
		{name: "auto short output", mode: "auto", lines: 20, height: 24, interactive: true},
		{name: "auto long output", mode: "auto", lines: 24, height: 24, interactive: true, want: true},
		{name: "always interactive", mode: "always", interactive: true, want: true},
		{name: "always redirected", mode: "always", interactive: false},
		{name: "never", mode: "never", lines: 100, height: 24, interactive: true},
		{name: "invalid mode", mode: "sometimes", lines: 100, height: 24, interactive: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := shouldPage(test.mode, test.lines, test.height, test.interactive); got != test.want {
				t.Errorf("shouldPage(%q, %d, %d, %t) = %t, want %t", test.mode, test.lines, test.height, test.interactive, got, test.want)
			}
		})
	}
}
