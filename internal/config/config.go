// Package config loads the DragonCloudSync daemon configuration from the
// YAML file in the configured data directory.
package config

import (
	"errors"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"
)

// FIPSMode toggles the use of FIPS-approved cryptographic algorithms for
// at-rest encryption, signing and the sync channel.
type FIPSMode bool

// Config is the top-level daemon configuration.
type Config struct {
	DataDir string   `yaml:"data_dir"`
	FIPS    FIPSMode `yaml:"fips"`

	Sync       SyncConfig      `yaml:"sync"`
	Mesh       MeshConfig      `yaml:"mesh"`
	Groups     GroupsConfig    `yaml:"groups"`
	Scheduler  SchedulerConfig `yaml:"scheduler"`
	PluginDirs []string        `yaml:"plugin_dirs"`
}

// SyncConfig controls background synchronization behaviour.
type SyncConfig struct {
	Enabled bool `yaml:"enabled"`
	// IntervalSeconds is the periodic sync tick.
	IntervalSeconds int `yaml:"interval_seconds"`
	// RemoteURL is the legacy/manual sync endpoint (LAN mesh is preferred).
	RemoteURL string `yaml:"remote_url"`
}

// MeshConfig controls LAN mesh behaviour.
type MeshConfig struct {
	// DiscoveryIntervalSeconds is how often peers are looked up.
	DiscoveryIntervalSeconds int `yaml:"discovery_interval_seconds"`
	// Port is the UDP port used for mDNS discovery.
	Port int `yaml:"port"`
	// SyncPort is the TCP port the mesh sync channel listens on.
	SyncPort int `yaml:"sync_port"`
}

// GroupsConfig controls group key behaviour.
type GroupsConfig struct {
	// MaxGroupSize is the maximum members allowed in a group.
	MaxGroupSize int `yaml:"max_group_size"`
}

// SchedulerConfig controls the alarm/notification scheduler.
type SchedulerConfig struct {
	Enabled bool `yaml:"enabled"`
}

// DefaultConfigFileName is the file name of the daemon configuration file
// placed inside the data directory.
const DefaultConfigFileName = "config.yaml"

// DefaultConfig returns the default configuration.
func DefaultConfig() *Config {
	dataDir := "/var/lib/dragoncloudsync"
	return &Config{
		DataDir: dataDir,
		FIPS:    false,
		Sync: SyncConfig{
			Enabled:         true,
			IntervalSeconds: 30,
			RemoteURL:       "",
		},
		Mesh: MeshConfig{
			DiscoveryIntervalSeconds: 10,
			Port:                     5353,
			SyncPort:                 50051,
		},
		Groups:     GroupsConfig{MaxGroupSize: 16},
		Scheduler:  SchedulerConfig{Enabled: true},
		PluginDirs: []string{filepath.Join(dataDir, "plugins")},
	}
}

// ConfigFilePath returns the default location of the daemon configuration
// file: <data_dir>/config.yaml.
func ConfigFilePath() string {
	return filepath.Join(DefaultConfig().DataDir, DefaultConfigFileName)
}

// Load reads the daemon configuration from the default config file location
// (see ConfigFilePath) and falls back to the built-in defaults when the file is
// absent.
func Load() (*Config, error) {
	return LoadFrom(ConfigFilePath())
}

// LoadFrom reads the configuration from the given file path.
func LoadFrom(path string) (*Config, error) {
	cfg := DefaultConfig()
	if path == "" {
		cfg.DataDir = DefaultConfig().DataDir
		return cfg, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return cfg, nil
		}
		return nil, err
	}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, err
	}
	if cfg.DataDir == "" {
		cfg.DataDir = filepath.Dir(path)
	}
	return cfg, nil
}

// DataDirOrDefault returns the configured data directory.
func (c *Config) DataDirOrDefault() string {
	if c.DataDir == "" {
		return DefaultConfig().DataDir
	}
	return c.DataDir
}

// SyncInterval returns the configured sync interval.
func (c *Config) SyncInterval() time.Duration {
	if c.Sync.IntervalSeconds <= 0 {
		return 30 * time.Second
	}
	return time.Duration(c.Sync.IntervalSeconds) * time.Second
}

// DiscoveryInterval returns the configured mesh discovery interval.
func (c *Config) DiscoveryInterval() time.Duration {
	if c.Mesh.DiscoveryIntervalSeconds <= 0 {
		return 10 * time.Second
	}
	return time.Duration(c.Mesh.DiscoveryIntervalSeconds) * time.Second
}

// MeshSyncPort returns the TCP port the mesh sync channel listens on.
func (c *Config) MeshSyncPort() int {
	if c.Mesh.SyncPort <= 0 {
		return 50051
	}
	return c.Mesh.SyncPort
}
