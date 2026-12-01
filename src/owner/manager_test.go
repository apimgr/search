package owner

import "testing"

func TestScopeAllows(t *testing.T) {
	tests := []struct {
		actual   string
		required string
		want     bool
	}{
		{actual: ScopeRead, required: ScopeRead, want: true},
		{actual: ScopeRead, required: ScopeReadWrite, want: false},
		{actual: ScopeReadWrite, required: ScopeRead, want: true},
		{actual: ScopeReadWrite, required: ScopeReadWrite, want: true},
		{actual: ScopeReadWrite, required: ScopeGlobal, want: false},
		{actual: ScopeGlobal, required: ScopeRead, want: true},
		{actual: ScopeGlobal, required: ScopeReadWrite, want: true},
		{actual: ScopeGlobal, required: ScopeGlobal, want: true},
		{actual: "unknown", required: ScopeRead, want: false},
		{actual: ScopeGlobal, required: "unknown", want: false},
	}
	for _, test := range tests {
		if got := ScopeAllows(test.actual, test.required); got != test.want {
			t.Errorf("ScopeAllows(%q, %q) = %t, want %t", test.actual, test.required, got, test.want)
		}
	}
}
