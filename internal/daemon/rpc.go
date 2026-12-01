// Package daemon runs the long-running DragonCloudSync sync process and
// exposes the gRPC control / sync surface consumed by the tray GUI, CLI and
// app front-ends.
package daemon

import (
	"net"

	"google.golang.org/grpc"
	"google.golang.org/grpc/reflection"
)

// Server is the gRPC server that fronts the sync daemon.
type Server struct {
	srv *grpc.Server
}

// NewGRPCServer creates a new gRPC server with reflection enabled.
func NewGRPCServer() (*Server, error) {
	srv := grpc.NewServer(
		grpc.ChainUnaryInterceptor(),
	)
	reflection.Register(srv, "dragoncloudsync.DragonCloud", grpc.ServerReflectionInfo())
	return &Server{srv: srv}, nil
}

// Start registers the daemon's gRPC service and starts serving on lis.
func (s *Server) Start(lis net.Listener) error {
	s.srv.RegisterService((*DragonCloudServer,)(nil), lis)
	return nil
}

// Stop gracefully shuts the gRPC server down.
func (s *Server) Stop() error {
	return s.srv.Stop()
}
