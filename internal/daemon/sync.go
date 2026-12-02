// SyncEngine coordinates background synchronization cycles against the local
// file store. It owns the in-memory document map that backs the sync daemon and
// runs the periodic sync loop while the daemon is running.
package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/dragon-enterprises/dragoncloudsync/internal/config"
)

// SyncEngine coordinates background sync cycles.
type SyncEngine struct {
	cfg      *config.Config
	interval time.Duration

	mu         sync.Mutex
	running    bool
	files      map[string]string
	stopCtx    context.Context
	stopCancel context.CancelFunc
}

// NewSyncEngine creates a new SyncEngine. An interval <= 0 disables the
// periodic loop (manual SyncNow calls only).
func NewSyncEngine(cfg *config.Config, interval time.Duration) *SyncEngine {
	if cfg == nil {
		cfg = config.DefaultConfig()
	}
	return &SyncEngine{
		cfg:      cfg,
		interval: interval,
		files:    make(map[string]string),
	}
}

// Running reports whether the periodic sync loop is active.
func (s *SyncEngine) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

// Start begins the periodic sync loop until the context is cancelled.
func (s *SyncEngine) Start(ctx context.Context) error {
	if s.interval <= 0 {
		return errors.New("sync engine: interval must be positive")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.running {
		return nil
	}
	stopCtx, cancel := context.WithCancel(ctx)
	s.stopCtx = stopCtx
	s.stopCancel = cancel
	s.running = true
	go s.loop(stopCtx)
	return nil
}

// Stop stops the periodic sync loop. Stopping an idle engine is a no-op.
func (s *SyncEngine) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.running {
		return nil
	}
	s.running = false
	if s.stopCancel != nil {
		s.stopCancel()
	}
	return nil
}

// loop ticks at the configured interval and runs a sync pass per tick.
func (s *SyncEngine) loop(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.SyncNow(ctx); err != nil {
				return
			}
		}
	}
}

// SyncNow runs a single sync pass. With no peer topology configured the pass
// loads the local .md document set from the configured data directory into the
// in-memory store.
func (s *SyncEngine) SyncNow(ctx context.Context) error {
	_ = ctx // context accepted for interface symmetry; local passes are blocking
	dataDir := s.cfg.DataDirOrDefault()
	if dataDir == "" {
		return nil
	}
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		// Data directory does not exist yet; nothing to sync.
		return nil
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if !strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
			continue
		}
		full := filepath.Join(dataDir, entry.Name())
		content, err := os.ReadFile(full)
		if err != nil {
			return err
		}
		s.Store(filepath.ToSlash(filepath.Join(".", entry.Name())), string(content))
	}
	return nil
}

// Store records the content that belongs to the given document path.
func (s *SyncEngine) Store(path string, content string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[path] = content
}

// Load returns the stored content for path.
func (s *SyncEngine) Load(path string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	content, ok := s.files[path]
	return content, ok
}
