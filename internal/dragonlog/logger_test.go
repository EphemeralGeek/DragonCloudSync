package dragonlog

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestNewWritesToWriter verifies the logger writes to the supplied writer.
func TestNewWritesToWriter(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf)
	l.Logger.Println("hello", "key", "value")
	require.Contains(t, buf.String(), "hello")
}

// TestDefaultLoggerReturnsLogger verifies the default logger is usable.
func TestDefaultLoggerReturnsLogger(t *testing.T) {
	require.NotNil(t, DefaultLogger())
}

// TestNewWritesTimestampedLine verifies the logger prefixes messages with the
// package name and writes them to the supplied writer.
func TestNewWritesTimestampedLine(t *testing.T) {
	var buf bytes.Buffer
	l := New(&buf)
	l.Logger.Println("hello", "key", "value")
	require.Contains(t, buf.String(), "[DragonCloudSync]")
	require.Contains(t, buf.String(), "hello")
}
