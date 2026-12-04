package daemon

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/dragon-enterprises/dragoncloudsync/internal/config"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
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

func TestServerSyncAdoptsIncomingWhenNoLocalContent(t *testing.T) {
	srv := newTestGRPCServer(t)
	resp, err := srv.Sync(context.Background(), &DragonSyncRequest{Path: "/notes/todo.md", Content: "hello world"})
	require.NoError(t, err)
	require.Equal(t, "/notes/todo.md", resp.Path)
	require.Equal(t, "hello world", resp.Content)
	require.Empty(t, resp.Conflicts)

	base, ok := srv.engine.Base("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "hello world", base)
}

func TestServerSyncNoopWhenPeerContentMatchesBase(t *testing.T) {
	srv := newTestGRPCServer(t)
	srv.engine.MarkSynced("/notes/todo.md", "hello world")
	resp, err := srv.Sync(context.Background(), &DragonSyncRequest{Path: "/notes/todo.md", Content: "hello world"})
	require.NoError(t, err)
	require.Equal(t, "hello world", resp.Content)
	require.Empty(t, resp.Conflicts)
}

func TestServerSyncMergesCleanly(t *testing.T) {
	srv := newTestGRPCServer(t)
	srv.engine.MarkSynced("/notes/todo.md", "base")
	resp, err := srv.Sync(context.Background(), &DragonSyncRequest{Path: "/notes/todo.md", Content: "peer-edit"})
	require.NoError(t, err)
	require.Equal(t, "peer-edit", resp.Content)
	require.Empty(t, resp.Conflicts)

	base, ok := srv.engine.Base("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "peer-edit", base)
}

func TestServerSyncReportsConflictWhenBothSidesChanged(t *testing.T) {
	srv := newTestGRPCServer(t)
	srv.engine.MarkSynced("/notes/todo.md", "base")
	srv.engine.Store("/notes/todo.md", "left-edit")

	resp, err := srv.Sync(context.Background(), &DragonSyncRequest{Path: "/notes/todo.md", Content: "right-edit"})
	require.NoError(t, err)
	require.Len(t, resp.Conflicts, 1)
	c := resp.Conflicts[0]
	require.Equal(t, 1, c.Line)
	require.Equal(t, "base", c.Base)
	require.Equal(t, "left-edit", c.Left)
	require.Equal(t, "right-edit", c.Right)

	base, ok := srv.engine.Base("/notes/todo.md")
	require.True(t, ok)
	require.Equal(t, "base", base)
}

func TestServerSyncRejectsEmptyPath(t *testing.T) {
	srv := newTestGRPCServer(t)
	resp, err := srv.Sync(context.Background(), &DragonSyncRequest{Content: "hello world"})
	require.Error(t, err)
	require.Nil(t, resp)
}

// TestDragonCloudServiceDescSyncHandlerInvokesServerSync is a regression test
// for the registered gRPC Sync method wiring: the MethodHandler registered on
// the dragonCloudServiceDesc must forward the peer request through the unary
// interceptor chain into the backing Server.Sync implementation and return its
// response. It must not short-circuit and return an empty reply.
func TestDragonCloudServiceDescSyncHandlerInvokesServerSync(t *testing.T) {
	srv := newTestGRPCServer(t)
	var called bool
	var intercepted *DragonSyncRequest
	interceptor := grpc.UnaryServerInterceptor(func(ctx context.Context, req interface{}, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		called = true
		if msg, ok := req.(*DragonSyncRequest); ok {
			intercepted = msg
		}
		return handler(ctx, req)
	})
	g := grpc.NewServer(grpc.ChainUnaryInterceptor(interceptor))
	g.RegisterService(dragonCloudServiceDesc, srv)
	handler := dragonCloudServiceDesc.Methods[0].Handler

	dec := func(v any) error {
		return json.Unmarshal([]byte(`{"path":"/notes/todo.md","content":"hello world"}`), v)
	}
	resp, err := handler(srv, context.Background(), dec, interceptor)
	require.NoError(t, err)
	require.NotNil(t, resp)
	require.True(t, called, "registered handler must route through the unary interceptor")
	require.NotNil(t, intercepted)
	require.Equal(t, "/notes/todo.md", intercepted.Path)

	result, ok := resp.(*DragonSyncResponse)
	require.True(t, ok, "handler must return the Server.Sync response type, got %T", resp)
	require.Equal(t, "/notes/todo.md", result.Path)
	require.Equal(t, "hello world", result.Content)
	require.Empty(t, result.Conflicts)
}

// TestDragonCloudServiceDescSyncHandlerReportsMergeConflict verifies the full
// handler -> interceptor -> Server.Sync -> merge path surfaces conflicts.
func TestDragonCloudServiceDescSyncHandlerReportsMergeConflict(t *testing.T) {
	srv := newTestGRPCServer(t)
	srv.engine.MarkSynced("/notes/todo.md", "base")
	srv.engine.Store("/notes/todo.md", "left-edit")

	g := grpc.NewServer()
	g.RegisterService(dragonCloudServiceDesc, srv)
	handler := dragonCloudServiceDesc.Methods[0].Handler

	dec := func(v any) error {
		return json.Unmarshal([]byte(`{"path":"/notes/todo.md","content":"right-edit"}`), v)
	}
	resp, err := handler(srv, context.Background(), dec, nil)
	require.NoError(t, err)
	require.NotNil(t, resp)

	result, ok := resp.(*DragonSyncResponse)
	require.True(t, ok, "handler must return the Server.Sync response type, got %T", resp)
	require.Len(t, result.Conflicts, 1)
	require.Equal(t, "base", result.Conflicts[0].Base)
	require.Equal(t, "left-edit", result.Conflicts[0].Left)
	require.Equal(t, "right-edit", result.Conflicts[0].Right)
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
