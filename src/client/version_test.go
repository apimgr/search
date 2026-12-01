package main

import "testing"

func TestBuildEpoch(t *testing.T) {
	previous := BuildEpoch
	t.Cleanup(func() { BuildEpoch = previous })

	BuildEpoch = "1765112713"
	if got := buildEpoch(); got != 1765112713 {
		t.Fatalf("buildEpoch() = %d, want 1765112713", got)
	}
	BuildEpoch = "invalid"
	if got := buildEpoch(); got != 0 {
		t.Fatalf("buildEpoch() with invalid value = %d, want 0", got)
	}
}
