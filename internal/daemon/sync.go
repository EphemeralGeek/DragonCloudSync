// SyncEngine coordinates background synchronization cycles against the local
// file store. It owns the in-memory document map that backs the sync daemon and
// runs the periodic sync loop while the daemon is running.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/dragon-enterprises/dragoncloudsync/internal/config"
	"github.com/dragon-enterprises/dragoncloudsync/internal/merge"
	"github.com/dragon-enterprises/dragoncloudsync/internal/mesh"
)

// PeerSyncResult is the outcome of reconciling a single document against the
// content coming from one peer during a mesh sync exchange.
type PeerSyncResult struct {
	Path      string
	Content   string
	Conflicts []merge.ConflictInfo
}

// SyncEngine coordinates background sync cycles.
type SyncEngine struct {
	cfg      *config.Config
	interval time.Duration

	mu         sync.Mutex
	running    bool
	files      map[string]string
	bases      map[string]string
	peers      map[string]*mesh.Peer
	stopCtx    context.Context
	stopCancel context.CancelFunc

	// meshSync is the mesh sync pass that runs after each local sync (see
	// MeshSyncer). It is nil until the daemon wires in the mesh exchange.
	meshSync func(context.Context) error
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
		bases:    make(map[string]string),
		peers:    make(map[string]*mesh.Peer),
	}
}

// SetMeshSync sets the mesh sync pass that runs after each local sync. A nil
// function disables the mesh pass (local-only sync).
func (s *SyncEngine) SetMeshSync(fn func(context.Context) error) {
	s.meshSync = fn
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
			if s.meshSync != nil {
				// Transient mesh failures (a peer down, network blip) must not
				// stop the sync loop; the next tick retries.
				_ = s.meshSync(ctx)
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

// Base returns the last content that was agreed upon for the given document
// path (the merge base used for three-way merges). The second return value
// reports whether a base is known.
func (s *SyncEngine) Base(path string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	content, ok := s.bases[path]
	return content, ok
}

// MarkSynced records content as the last agreed-upon version for the given
// document path and stores it as the current document content.
func (s *SyncEngine) MarkSynced(path string, content string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.files[path] = content
	s.bases[path] = content
}

// RegisterPeer records peer as a trusted participant in mesh sync passes.
func (s *SyncEngine) RegisterPeer(peer *mesh.Peer) {
	if peer == nil || peer.NodeID == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.peers[peer.NodeID] = peer
}

// UnregisterPeer drops the trust entry for the given node ID.
func (s *SyncEngine) UnregisterPeer(nodeID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.peers, nodeID)
}

// Peers returns the trusted peers sorted by node ID for deterministic sync passes.
func (s *SyncEngine) Peers() []*mesh.Peer {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*mesh.Peer, 0, len(s.peers))
	for _, p := range s.peers {
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].NodeID < out[j].NodeID })
	return out
}

// Reconcile merges the incoming peer content for path into the local store
// via the recorded merge base and returns the resulting content together with
// any conflicts encountered. It owns the store bookkeeping (MarkSynced on clean
// merges, Store on conflict drafts) so the gRPC sync handler and mesh sync
// passes share a single merge implementation.
func (s *SyncEngine) Reconcile(path string, incoming string) (PeerSyncResult, error) {
	local, hasLocal := s.Load(path)
	if !hasLocal {
		// First sync for this path: adopt the peer's content as the document.
		s.MarkSynced(path, incoming)
		return PeerSyncResult{Path: path, Content: incoming}, nil
	}
	base, hasBase := s.Base(path)
	if !hasBase {
		// No merge base yet; the local content is the origin of the document.
		base = local
	}
	if base == incoming {
		// Peer content matches the last agreed version; local edits stand.
		return PeerSyncResult{Path: path, Content: local}, nil
	}
	merged, conflicts, err := merge.Merge3(base, local, incoming)
	if err != nil {
		return PeerSyncResult{}, err
	}
	if len(conflicts) > 0 {
		// Diverged with unresolved conflicts: keep the merged draft and hand
		// the conflicts back to the caller (tray / user resolution). The merge
		// base is intentionally left untouched.
		s.Store(path, merged)
		return PeerSyncResult{Path: path, Content: merged, Conflicts: conflicts}, nil
	}
	s.MarkSynced(path, merged)
	return PeerSyncResult{Path: path, Content: merged}, nil
}

// SyncPeer runs a single mesh sync pass against peer. For every document the
// engine holds locally it asks the peer channel (fetch) for the peer's content,
// reconciles it against the local store and collects the outcome. Clean merges
// advance the merge base; conflicts are surfaced per path.
func (s *SyncEngine) SyncPeer(ctx context.Context, peer *mesh.Peer, fetch func(context.Context, *mesh.Peer, string) (string, error)) ([]*PeerSyncResult, error) {
	if peer == nil || peer.NodeID == "" {
		return nil, errors.New("sync engine: mesh sync requires a peer")
	}
	paths := s.localPaths()
	results := make([]*PeerSyncResult, 0, len(paths))
	for _, path := range paths {
		content, err := fetch(ctx, peer, path)
		if err != nil {
			return results, fmt.Errorf("sync engine: peer %s fetch for %q failed: %w", peer.NodeID, path, err)
		}
		res, err := s.Reconcile(path, content)
		if err != nil {
			return results, fmt.Errorf("sync engine: reconcile with peer %s failed for %q: %w", peer.NodeID, path, err)
		}
		results = append(results, &res)
	}
	return results, nil
}

// localPaths returns the sorted set of document paths currently held in the
// local store.
func (s *SyncEngine) localPaths() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	paths := make([]string, 0, len(s.files))
	for path := range s.files {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	return paths
}
