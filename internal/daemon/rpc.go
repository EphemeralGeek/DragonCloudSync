// Package daemon runs the long-running DragonCloudSync sync process and
// exposes the gRPC control / sync surface consumed by the tray GUI, CLI and
// app front-ends.
package daemon

import (
	"context"
	"errors"
	"fmt"
	"net"

	"github.com/dragon-enterprises/dragoncloudsync/internal/merge"
	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

// DragonCloud is the sync daemon gRPC service.
type DragonCloudServer interface {
	// Sync exchanges file revisions with a peer.
	Sync(ctx context.Context, req *DragonSyncRequest) (*DragonSyncResponse, error)
}

// DragonSyncRequest is a single sync request from a peer.
type DragonSyncRequest struct {
	PeerID  string `json:"peer_id"`
	Path    string `json:"path"`
	Content string `json:"content"`
}

// DragonSyncResponse is a single sync response to a peer. Conflicts carries
// the merge conflicts detected during the sync; it is empty when the merge
// completed cleanly.
type DragonSyncResponse struct {
	Path      string               `json:"path"`
	Content   string               `json:"content"`
	Conflicts []merge.ConflictInfo `json:"conflicts,omitempty"`
}

// dragonCloudServiceDesc describes the DragonCloud gRPC service.
var dragonCloudServiceDesc = &grpc.ServiceDesc{
	ServiceName: "dragoncloudsync.DragonCloud",
	HandlerType: (*DragonCloudServer)(nil),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "Sync",
			Handler: func(srv any, ctx context.Context, dec func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
				if interceptor == nil {
					interceptor = func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
						return handler(ctx, req)
					}
				}
				var req DragonSyncRequest
				if err := dec(&req); err != nil {
					return nil, fmt.Errorf("dragoncloudsync: decode sync request: %w", err)
				}
				return interceptor(ctx, &req, &grpc.UnaryServerInfo{Server: srv, FullMethod: "/dragoncloudsync.Dragoncloud.DragonCloud/Sync"}, func(ctx context.Context, r any) (any, error) {
					return srv.(DragonCloudServer).Sync(ctx, r.(*DragonSyncRequest))
				})
			},
		},
	},
}

// Server is the gRPC server that fronts the sync daemon. It is backed by the
// daemon's SyncEngine, which owns the in-memory document store that incoming
// peer content is written to.
type Server struct {
	srv    *grpc.Server
	engine *SyncEngine
}

// NewGRPCServer creates a new gRPC server backed by the given sync engine and
// with reflection enabled.
func NewGRPCServer(engine *SyncEngine) (*Server, error) {
	if engine == nil {
		return nil, errors.New("dragoncloudsync: grpc server requires a sync engine")
	}
	srv := grpc.NewServer()
	reflection.Register(srv)
	return &Server{srv: srv, engine: engine}, nil
}

// Start registers the daemon's gRPC service on lis.
func (s *Server) Start(lis net.Listener) error {
	s.srv.RegisterService(dragonCloudServiceDesc, s)
	return nil
}

// Serve registers the daemon's gRPC service and serves on lis until the ctx
// is cancelled, at which point the server is shut down.
func (s *Server) Serve(ctx context.Context, lis net.Listener) error {
	if err := s.Start(lis); err != nil {
		return err
	}
	serveErr := make(chan error, 1)
	go func() { serveErr <- s.srv.Serve(lis) }()
	select {
	case <-ctx.Done():
		return s.Stop()
	case err := <-serveErr:
		return err
	}
}

// Stop gracefully shuts the gRPC server down.
func (s *Server) Stop() error {
	s.srv.Stop()
	return nil
}

// Sync implements the DragonCloud gRPC service. It reconciles the incoming
// peer document against the local store via a deterministic three-way merge
// and returns the resulting content along with any conflicts encountered.
func (s *Server) Sync(ctx context.Context, req *DragonSyncRequest) (*DragonSyncResponse, error) {
	if req == nil || req.Path == "" {
		return nil, errors.New("dragoncloudsync: sync request requires a non-empty path")
	}
	result, err := s.engine.Reconcile(req.Path, req.Content)
	if err != nil {
		return nil, fmt.Errorf("dragoncloudsync: merge failed for %q: %w", req.Path, err)
	}
	return &DragonSyncResponse{Path: result.Path, Content: result.Content, Conflicts: result.Conflicts}, nil
}
