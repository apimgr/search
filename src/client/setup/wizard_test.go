package setup

import "testing"

func TestNeedsInlineWizard(t *testing.T) {
	tests := []struct {
		name    string
		term    string
		columns int
		want    bool
	}{
		{name: "dumb terminal", term: "dumb", columns: 120, want: true},
		{name: "narrow terminal", term: "xterm-256color", columns: 39, want: true},
		{name: "minimum full screen width", term: "xterm-256color", columns: 40, want: false},
		{name: "wide terminal", term: "xterm-256color", columns: 120, want: false},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := needsInlineWizard(test.term, test.columns); got != test.want {
				t.Errorf("needsInlineWizard(%q, %d) = %t, want %t", test.term, test.columns, got, test.want)
			}
		})
	}
}
