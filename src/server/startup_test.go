package server

import (
	"errors"
	"reflect"
	"testing"
)

func TestSchedulerStartsAfterBackupPreparation(t *testing.T) {
	var sequence []string
	startSchedulerAfterBackupPreparation(func() error {
		sequence = append(sequence, "prepare-backup")
		return nil
	}, func() {
		sequence = append(sequence, "start-scheduler")
	})
	if want := []string{"prepare-backup", "start-scheduler"}; !reflect.DeepEqual(sequence, want) {
		t.Fatalf("startup order = %v, want %v", sequence, want)
	}
}

func TestBackupPreparationFailureDoesNotPreventScheduler(t *testing.T) {
	wantErr := errors.New("backup path is not writable")
	started := false
	startSchedulerAfterBackupPreparation(func() error { return wantErr }, func() { started = true })
	if !started {
		t.Fatal("scheduler did not start after warning-only backup preparation failure")
	}
}
