package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/dragon-enterprises/dragoncloudsync/internal/config"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/test/bufconn"
)

func newTestGRPCServer(t *testing.T) *Server {
	t.Helper()
	srv, err := NewGRPCServer(NewSyncEngine(&config.Config{}, time.Second))
	require.NoError(t, err)
	return srv
}

func TestNewGRPCServerRequiresEngine(t *testing.T) {
	_, err := NewGRPCServer(nil)
	require.Error(t, err)
}

func TestServerSyncStoresAndReturnsContent(t *testing.T) {
	srv := newTestGRPCServer(t)
	resp, err := srv.Sync(context.Background(), &DragonSyncRequest{Path: "/notes/todo.md", Content: "hello world"})
	require.NoError(t, err)
	require.Equal(t, "/notes/todo.md", resp.Path)
	require.Equal(t, "hello world", resp.Content)

	content, ok := srv.engine.Load("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "hello world", content)
}

func TestServerSyncRejectsEmptyPath(t *testing.T) {
	srv := newTestGRPCServer(t)
	resp, err := srv.Sync(context.Background(), &DragonSyncRequest{Content: "hello world"})
	require.Error(t, err)
	require.Nil(t, resp)
}

func TestServerServeStopsOnContextCancel(t *testing.T) {
	srv := newTestGRPCServer(t)
	lis := bufconn.Listen(1024 * 1024)
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ctx, lis) }()
	cancel()
	require.NoError(t, <-errCh)
}
