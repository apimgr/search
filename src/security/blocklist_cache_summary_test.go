package security

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBlocklistCacheSummaryContainsMetadataOnly(t *testing.T) {
	securityDir := t.TempDir()
	blocklistDir := filepath.Join(securityDir, "blocklists")
	if err := os.MkdirAll(blocklistDir, 0700); err != nil {
		t.Fatal(err)
	}
	const rule = "8.8.8.8"
	if err := os.WriteFile(filepath.Join(blocklistDir, "test-source.txt"), []byte(rule+"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	manager := NewBlocklistManagerWithSecurityDir(t.TempDir(), securityDir, []BlocklistSource{{
		Name: "test-source", Type: "ip", Format: "plain", Enabled: true,
	}})

	data, err := json.Marshal(manager.CacheSummary())
	if err != nil {
		t.Fatal(err)
	}
	var summary struct {
		Sources []struct {
			ID        string `json:"id"`
			RuleCount int    `json:"rule_count"`
			UpdatedAt string `json:"updated_at"`
		} `json:"sources"`
		TotalRules int `json:"total_rules"`
	}
	if err := json.Unmarshal(data, &summary); err != nil {
		t.Fatal(err)
	}
	if summary.TotalRules != 1 || len(summary.Sources) != 1 {
		t.Fatalf("summary = %s, want one source and one rule", data)
	}
	if summary.Sources[0].ID != "test-source" || summary.Sources[0].RuleCount != 1 || summary.Sources[0].UpdatedAt == "" {
		t.Fatalf("source summary = %+v, want id, count, and update time", summary.Sources[0])
	}
	if strings.Contains(string(data), rule) {
		t.Fatalf("summary exposed a blocked rule: %s", data)
	}
}
