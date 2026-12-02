package daemon

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/test/bufconn"
)

func TestServerSyncStoresAndReturnsContent(t *testing.T) {
	srv, err := NewGRPCServer()
	require.NoError(t, err)
	resp, err := srv.Sync(context.Background(), &DragonSyncRequest{Path: "/notes/todo.md", Content: "hello world"})
	require.NoError(t, err)
	require.Equal(t, "/notes/todo.md", resp.Path)
	require.Equal(t, "hello world", resp.Content)
}

func TestServerServeStopsOnContextCancel(t *testing.T) {
	srv, err := NewGRPCServer()
	require.NoError(t, err)
	lis := bufconn.Listen(1024 * 1024)
	ctx, cancel := context.WithCancel(context.Background())
	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ctx, lis) }()
	cancel()
	require.NoError(t, <-errCh)
}
