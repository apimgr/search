package direct

import "testing"

func TestSafeHandlerUsesExplicitlyConfiguredReputationKeys(t *testing.T) {
	t.Setenv("GOOGLE_SAFE_BROWSING_API_KEY", "env-google-key")
	t.Setenv("PHISHTANK_API_KEY", "env-phishtank-key")

	handler := NewSafeHandler()
	googleKey, phishTankKey := handler.reputationAPIKeys()
	if googleKey != "" || phishTankKey != "" {
		t.Fatal("NewSafeHandler read undeclared reputation-key environment variables")
	}

	handler.SetReputationAPIKeys("configured-google-key", "configured-phishtank-key")
	googleKey, phishTankKey = handler.reputationAPIKeys()
	if googleKey != "configured-google-key" || phishTankKey != "configured-phishtank-key" {
		t.Fatalf("configured keys = (%q, %q), want explicit values", googleKey, phishTankKey)
	}
}
