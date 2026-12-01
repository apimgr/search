package app

import "testing"

func TestSetupTokenForBannerDisclosesOnlyNewlyGeneratedToken(t *testing.T) {
	tests := []struct {
		name      string
		token     string
		generated bool
		want      string
	}{
		{name: "generated", token: "adm_new-token", generated: true, want: "adm_new-token"},
		{name: "preconfigured", token: "adm_existing-token", want: ""},
		{name: "missing", generated: true, want: ""},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := setupTokenForBanner(test.token, test.generated); got != test.want {
				t.Fatalf("setupTokenForBanner() = %q, want %q", got, test.want)
			}
		})
	}
}
