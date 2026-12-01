package server

import (
	"errors"
	"log/slog"
)

// ReopenLogs rotates and reopens every configured log output.
func (s *Server) ReopenLogs() error {
	if s == nil || s.logManager == nil {
		return errors.New("log manager is unavailable")
	}
	return s.logManager.RotateAll()
}

// DumpStatus writes a credential-free snapshot of server health to the log.
func (s *Server) DumpStatus() {
	if s == nil {
		slog.Warn("server status requested before initialization")
		return
	}
	health := s.buildHealthInfo()
	slog.Info("Server status",
		"status", health.Status,
		"version", health.Version,
		"mode", health.Mode,
		"uptime", health.Uptime,
		"database", health.Checks.Database,
		"cache", health.Checks.Cache,
		"disk", health.Checks.Disk,
		"scheduler", health.Checks.Scheduler,
	)
}
