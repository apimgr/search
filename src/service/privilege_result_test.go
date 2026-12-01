package service

import (
	"errors"
	"testing"
)

func TestEscalationResultStopsParentAfterChildSuccess(t *testing.T) {
	if err := escalationResult(nil); !errors.Is(err, ErrEscalationHandled) {
		t.Fatalf("escalationResult(nil) = %v, want ErrEscalationHandled", err)
	}

	childErr := errors.New("elevated child failed")
	if err := escalationResult(childErr); !errors.Is(err, childErr) {
		t.Fatalf("escalationResult(child failure) = %v, want %v", err, childErr)
	}
}
