package app

import (
	"errors"
	"reflect"
	"testing"
)

func TestRootStartupSetupCreatesAccountBeforeDirectories(t *testing.T) {
	tests := []struct {
		name        string
		container   bool
		wantSequence []string
	}{
		{
			name: "host",
			wantSequence: []string{
				"account",
				"system directories",
				"runtime directories",
				"ownership",
			},
		},
		{
			name: "container",
			container: true,
			wantSequence: []string{
				"account",
				"runtime directories",
				"ownership",
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var sequence []string
			callback := func(name string) func() error {
				return func() error {
					sequence = append(sequence, name)
					return nil
				}
			}
			if _, err := runRootStartupSetup(
				test.container,
				callback("account"),
				callback("system directories"),
				callback("runtime directories"),
				callback("ownership"),
			); err != nil {
				t.Fatalf("runRootStartupSetup() error = %v", err)
			}
			if !reflect.DeepEqual(sequence, test.wantSequence) {
				t.Fatalf("startup sequence = %v, want %v", sequence, test.wantSequence)
			}
		})
	}
}

func TestRootStartupSetupStopsAfterAccountFailure(t *testing.T) {
	wantErr := errors.New("account creation failed")
	called := false
	step, err := runRootStartupSetup(
		false,
		func() error { return wantErr },
		func() error { called = true; return nil },
		func() error { called = true; return nil },
		func() error { called = true; return nil },
	)
	if step != "create service account" || !errors.Is(err, wantErr) {
		t.Fatalf("runRootStartupSetup() = (%q, %v), want account creation error", step, err)
	}
	if called {
		t.Fatal("directory setup continued after service-account creation failed")
	}
}
