// Package dragonlog provides structured logging for the DragonCloudSync daemon.
package dragonlog

import (
	"io"
	"log"
	"os"
)

// Logger is a thin wrapper around the standard log package.
type Logger struct {
	*log.Logger
}

// New creates a Logger that writes to the given writer.
func New(w io.Writer) *Logger {
	return &Logger{Logger: log.New(w, "[DragonCloudSync] ", log.LstdFlags|log.Lshortfile)}
}

// DefaultLogger returns a logger that writes to stderr.
func DefaultLogger() *Logger {
	return New(os.Stderr)
}
