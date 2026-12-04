package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// repoRoot returns the repository root (two levels above cmd/dragoncloudsync-tray).
func repoRoot(t *testing.T) string {
	t.Helper()
	here, err := os.Getwd()
	require.NoError(t, err)
	return filepath.Join(here, "..", "..")
}

// TestPackageTrayScriptExists verifies the tray packaging script exists and is
// executable.
func TestPackageTrayScriptExists(t *testing.T) {
	root := repoRoot(t)
	script := filepath.Join(root, "scripts", "package-tray.sh")
	info, err := os.Stat(script)
	require.NoError(t, err)
	require.False(t, info.IsDir(), "package-tray.sh must be a file")
	require.True(t, info.Mode()&0o111 != 0, "package-tray.sh must be executable")
}

// TestPackageTrayHostBuild verifies the packaging script builds the tray
// binary for the host platform and produces a non-empty output.
func TestPackageTrayHostBuild(t *testing.T) {
	root := repoRoot(t)
	script := filepath.Join(root, "scripts", "package-tray.sh")
	out := filepath.Join(root, "dist", "dragoncloudsync-tray")
	defer os.Remove(out)

	cmd := exec.Command(script, "host")
	cmd.Dir = root
	outbuf, err := cmd.CombinedOutput()
	require.NoError(t, err, "packaging script failed: %s", outbuf)

	info, err := os.Stat(out)
	require.NoError(t, err, "expected the host tray binary at %s", out)
	require.False(t, info.IsDir())
	require.Greater(t, info.Size(), int64(0), "expected a non-empty tray binary")
}

// TestPackageTrayUnknownPlatform verifies the packaging script rejects an
// unknown platform rather than producing a build.
func TestPackageTrayUnknownPlatform(t *testing.T) {
	root := repoRoot(t)
	script := filepath.Join(root, "scripts", "package-tray.sh")

	cmd := exec.Command(script, "not-a-platform")
	cmd.Dir = root
	_, err := cmd.CombinedOutput()
	require.Error(t, err, "expected an error for an unknown platform")
}
