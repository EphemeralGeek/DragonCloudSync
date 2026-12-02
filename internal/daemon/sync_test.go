package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/dragon-enterprises/dragoncloudsync/internal/config"
	"github.com/stretchr/testify/require"
)

func TestSyncEngineRunningFalseWhenNew(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	require.False(t, s.Running())
}

func TestSyncEngineStartStop(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	ctx := context.Background()
	require.NoError(t, s.Start(ctx))
	require.True(t, s.Running())
	require.NoError(t, s.Stop())
	require.False(t, s.Running())
}

func TestSyncEngineStoreAndLoad(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	s.Store("/notes/todo.md", "hello world")
	content, ok := s.Load("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "hello world", content)
	_, ok = s.Load("/missing.md")
	require.False(t, ok)
}

// TestSyncEngineSyncNowIsNoopWhenIdle verifies a manual sync pass succeeds
// without errors on a freshly created engine.
func TestSyncEngineSyncNowIsNoopWhenIdle(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	require.NoError(t, s.SyncNow(context.Background()))
}

// TestSyncEngineStopWhenNotRunningIsNoop verifies stopping an idle engine is safe.
func TestSyncEngineStopWhenNotRunningIsNoop(t *testing.T) {
	s := NewSyncEngine(&config.Config{}, time.Second)
	require.NoError(t, s.Stop())
}
