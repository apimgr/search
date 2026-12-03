package postal

import "testing"

func TestNormalizeUSZIP(t *testing.T) {
	tests := []struct {
		input string
		want  string
		valid bool
	}{
		{input: "90210", want: "90210", valid: true},
		{input: "10001-1234", want: "10001", valid: true},
		{input: "1234", valid: false},
		{input: "123456", valid: false},
		{input: "10001-123", valid: false},
		{input: "10001 1234", valid: false},
	}
	for _, tt := range tests {
		got, valid := NormalizeUSZIP(tt.input)
		if got != tt.want || valid != tt.valid {
			t.Errorf("NormalizeUSZIP(%q) = (%q, %v), want (%q, %v)", tt.input, got, valid, tt.want, tt.valid)
		}
	}
}
