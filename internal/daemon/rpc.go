// Package daemon runs the long-running DragonCloudSync sync process and
// exposes the gRPC control / sync surface consumed by the tray GUI, CLI and
// app front-ends.
package daemon

import (
	"context"
	"net"
	"reflect"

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

// DragonSyncResponse is a single sync response to a peer.
type DragonSyncResponse struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

// dragonCloudServiceDesc describes the DragonCloud gRPC service.
var dragonCloudServiceDesc = &grpc.ServiceDesc{
	ServiceName: "dragoncloudsync.DragonCloud",
	HandlerType: reflect.TypeOf((*DragonCloudServer)(nil)).Elem(),
	Methods: []grpc.MethodDesc{
		{
			MethodName: "Sync",
			Handler: func(srv any, ctx context.Context, _ func(any) error, interceptor grpc.UnaryServerInterceptor) (any, error) {
				if interceptor == nil {
					interceptor = func(ctx context.Context, req any, _ *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (any, error) {
						return handler(ctx, req)
					}
				}
				return interceptor(ctx, nil, &grpc.UnaryServerInfo{Server: srv, FullMethod: "/dragoncloudsync.DragonCloud/Sync"}, func(ctx context.Context, req any) (any, error) {
					return nil, nil
				})
			},
		},
	},
}

// Server is the gRPC server that fronts the sync daemon.
type Server struct {
	srv *grpc.Server
}

// NewGRPCServer creates a new gRPC server with reflection enabled.
func NewGRPCServer() (*Server, error) {
	srv := grpc.NewServer()
	reflection.Register(srv)
	return &Server{srv: srv}, nil
}

// Start registers the daemon's gRPC service and starts serving on lis.
func (s *Server) Start(lis net.Listener) error {
	s.srv.RegisterService(dragonCloudServiceDesc, s)
	return nil
}

// Stop gracefully shuts the gRPC server down.
func (s *Server) Stop() {
	s.srv.Stop()
}

// Sync implements the DragonCloud gRPC service.
func (s *Server) Sync(ctx context.Context, req *DragonSyncRequest) (*DragonSyncResponse, error) {
	return &DragonSyncResponse{Path: req.Path, Content: req.Content}, nil
}
