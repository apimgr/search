package geoip

import "testing"

func TestDatabaseInfoOmitsUnavailableDatabases(t *testing.T) {
	info := NewLookup(DefaultGeoIPConfig()).DatabaseInfo()
	databases, ok := info["databases"].([]map[string]any)
	if !ok {
		t.Fatalf("databases has type %T, want []map[string]any", info["databases"])
	}
	if len(databases) != 0 {
		t.Fatalf("databases = %v, want no entries before loading", databases)
	}
}
