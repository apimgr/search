// Package config provides configuration persistence for single-instance mode.
// Per AI.md PART 5: server.yml is the ONLY source of truth. No cluster mode.
package config

import (
	"fmt"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/apimgr/search/src/database"
	"gopkg.in/yaml.v3"
)

// ConfigSync handles persisting configuration changes back to server.yml.
// Per AI.md PART 5: server.yml is the source of truth for all configuration.
// There is no cluster mode, no database-as-config-source-of-truth (AI.md line 2055).
type ConfigSync struct {
	config     *ServerConfig
	configPath string
	mu         sync.RWMutex
	lastSync   time.Time
}

func NewConfigSyncWithDB(db *database.DB, config *ServerConfig, configPath string) *ConfigSync {
	_ = db
	return NewConfigSync(config, configPath)
}

// NewConfigSync creates a new config sync manager.
func NewConfigSync(config *ServerConfig, configPath string) *ConfigSync {
	syncer := &ConfigSync{
		config:     config,
		configPath: configPath,
	}
	return syncer
}

// SaveSetting saves a config setting to server.yml (source of truth).
// Per AI.md PART 5: server.yml is always the source of truth for this single-instance app.
func (cs *ConfigSync) SaveSetting(key string, value interface{}) error {
	cs.mu.Lock()
	defer cs.mu.Unlock()

	return cs.saveToYml()
}

// LoadFromSource loads config from server.yml.
// Per AI.md PART 5: single-instance mode; already loaded from server.yml on startup.
func (cs *ConfigSync) LoadFromSource() error {
	return nil
}

// SyncToLocal is a no-op for single-instance mode.
// Per AI.md PART 5: server.yml is always current; no remote sync needed.
func (cs *ConfigSync) SyncToLocal() error {
	return nil
}

// syncToLocalConfig saves current config to server.yml.
func (cs *ConfigSync) syncToLocalConfig() error {
	if cs.configPath == "" {
		return fmt.Errorf("config path not set")
	}

	data, err := yaml.Marshal(cs.config)
	if err != nil {
		return fmt.Errorf("failed to marshal config: %w", err)
	}

	if err := os.WriteFile(cs.configPath, data, 0600); err != nil {
		return fmt.Errorf("failed to write config file: %w", err)
	}

	cs.lastSync = time.Now()
	slog.Debug("config synced to local file", "path", cs.configPath)
	return nil
}

// saveToYml saves config directly to server.yml.
func (cs *ConfigSync) saveToYml() error {
	return cs.config.SaveServerConfigToFile(cs.configPath)
}

// LastSync returns the last sync time.
func (cs *ConfigSync) LastSync() time.Time {
	cs.mu.RLock()
	defer cs.mu.RUnlock()
	return cs.lastSync
}
