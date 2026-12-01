package engine

import "testing"

func TestRedditUserAgentIncludesRedditContactFormat(t *testing.T) {
	tests := []struct {
		name    string
		contact string
		want    string
	}{
		{name: "username", contact: "reader", want: "web:search:1.0 (by /u/reader)"},
		{name: "u prefix", contact: "u/reader", want: "web:search:1.0 (by /u/reader)"},
		{name: "reddit prefix", contact: "/u/reader", want: "web:search:1.0 (by /u/reader)"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			engine := NewReddit()
			engine.GetConfig().Settings["contact_username"] = test.contact
			if got := engine.userAgent(); got != test.want {
				t.Errorf("userAgent() = %q, want %q", got, test.want)
			}
		})
	}
}
