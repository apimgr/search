package health

import "testing"

func TestRegistryRetainsOrderAndCachedSafeValues(t *testing.T) {
	registry := NewRegistry()
	state := "ok"
	count := int64(7)
	if err := registry.Register("geoip_country", true, func() string { return state }); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register("blocklist_ads", false, func() string { return "private error detail" }); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterStat("searches_total", func() int64 { return count }); err != nil {
		t.Fatal(err)
	}
	state = "degraded"
	count = 12
	checks := registry.Checks()
	if len(checks) != 2 || checks[0].Key != "geoip_country" || checks[0].Status != "ok" || checks[1].Status != "error" {
		t.Fatalf("checks before refresh = %#v", checks)
	}
	stats := registry.Stats()
	if len(stats) != 1 || stats[0].Key != "searches_total" || stats[0].Value != 7 {
		t.Fatalf("stats before refresh = %#v", stats)
	}
	registry.Refresh()
	if got := registry.Checks()[0].Status; got != "degraded" {
		t.Fatalf("refreshed check status = %q, want degraded", got)
	}
	if got := registry.Stats()[0].Value; got != 12 {
		t.Fatalf("refreshed stat = %d, want 12", got)
	}
}

func TestRegistryRejectsDuplicateAndInvalidRegistrations(t *testing.T) {
	registry := NewRegistry()
	if err := registry.Register("geoip_country", false, func() string { return "ok" }); err != nil {
		t.Fatal(err)
	}
	if err := registry.Register("geoip_country", false, func() string { return "ok" }); err == nil {
		t.Fatal("duplicate check registration succeeded")
	}
	if err := registry.Register("../private", false, func() string { return "ok" }); err == nil {
		t.Fatal("invalid public key registration succeeded")
	}
}

func TestCoreChecksAreCachedAndRefreshedSeparately(t *testing.T) {
	registry := NewRegistry()
	calls := 0
	counter := int64(9)
	if err := registry.RegisterCore("database", true, func() string {
		calls++
		return "ok"
	}); err != nil {
		t.Fatal(err)
	}
	if err := registry.RegisterStat("requests_total", func() int64 { return counter }); err != nil {
		t.Fatal(err)
	}
	if calls != 0 {
		t.Fatalf("core probe ran during registration: calls=%d", calls)
	}
	if got := registry.CoreChecks(); len(got) != 1 || got[0].Status != "error" {
		t.Fatalf("initial core snapshot = %#v, want cached error", got)
	}
	if got := registry.Checks(); len(got) != 0 {
		t.Fatalf("core check appeared among dependency checks: %#v", got)
	}
	registry.RefreshCore()
	counter = 12
	registry.RefreshDependencies()
	if got := registry.Stats(); len(got) != 1 || got[0].Value != 12 {
		t.Fatalf("dependency refresh did not update paired counters: %#v", got)
	}
	registry.RefreshCore()
	if calls != 2 {
		t.Fatalf("core probe calls after refreshes = %d, want 2", calls)
	}
	if got := registry.CoreChecks(); len(got) != 1 || got[0].Status != "ok" {
		t.Fatalf("refreshed core snapshot = %#v, want ok", got)
	}
	if got := registry.Stats(); len(got) != 1 || got[0].Value != 12 {
		t.Fatalf("cached counters = %#v, want request count 12", got)
	}
	if registry.SnapshotTime().IsZero() {
		t.Fatal("health snapshot has no refresh timestamp")
	}
}
