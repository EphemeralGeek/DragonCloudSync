package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestDefaultConfig verifies default values.
func TestDefaultConfig(t *testing.T) {
	cfg := DefaultConfig()
	require.Equal(t, "/var/lib/dragoncloudsync", cfg.DataDir)
	require.False(t, bool(cfg.FIPS))
	require.True(t, cfg.Sync.Enabled)
	require.Equal(t, 30, cfg.Sync.IntervalSeconds)
	require.Equal(t, 10, cfg.Mesh.DiscoveryIntervalSeconds)
	require.Equal(t, 5353, cfg.Mesh.Port)
	require.Equal(t, 16, cfg.Groups.MaxGroupSize)
}

// TestLoadFromMissingFile verifies defaults are used when file is absent.
func TestLoadFromMissingFile(t *testing.T) {
	cfg, err := LoadFrom(filepath.Join(t.TempDir(), "nope.yaml"))
	require.NoError(t, err)
	require.NotNil(t, cfg)
	require.Equal(t, 30*time.Second, cfg.SyncInterval())
}

// TestLoadFromYAML verifies YAML overrides are applied.
func TestLoadFromYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "dragoncloudsync.yaml")
	content := "data_dir: /tmp/dcs\nfips: true\nsync:\n  enabled: false\n  interval_seconds: 60\n"
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	cfg, err := LoadFrom(path)
	require.NoError(t, err)
	require.Equal(t, "/tmp/dcs", cfg.DataDir)
	require.True(t, bool(cfg.FIPS))
	require.False(t, cfg.Sync.Enabled)
	require.Equal(t, 60, cfg.Sync.IntervalSeconds)
}
