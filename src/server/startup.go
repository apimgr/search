package server

import (
	"log/slog"
)

func startSchedulerAfterBackupPreparation(prepare func() error, start func()) {
	if err := prepare(); err != nil {
		slog.Error("backup directory preparation failed", "err", err)
	}
	start()
}
