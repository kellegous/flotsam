package mcp

import (
	"context"
	"net"
	"net/http"
	"net/url"

	"github.com/kellegous/poop"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type Server struct {
	listener net.Listener
	mux      *http.ServeMux
}

func (s *Server) Close() error {
	return s.listener.Close()
}

func (s *Server) URL() *url.URL {
	return &url.URL{
		Scheme: "http",
		Host:   s.listener.Addr().String(),
	}
}

func (s *Server) NewMCP(
	path string,
) *mcp.Server {
	svr := mcp.NewServer(&mcp.Implementation{
		Name:    "Historical Weather",
		Version: "1.0.0",
	}, nil)

	s.mux.Handle(path, mcp.NewStreamableHTTPHandler(
		func(req *http.Request) *mcp.Server {
			return svr
		},
		&mcp.StreamableHTTPOptions{
			Stateless: true,
		}))

	return svr
}

func NewServer() (*Server, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, poop.Chain(err)
	}
	return &Server{
		listener: l,
		mux:      http.NewServeMux(),
	}, nil
}

func (s *Server) Serve(ctx context.Context) error {
	svr := &http.Server{
		Handler: s.mux,
	}

	go func() {
		<-ctx.Done()
		_ = svr.Shutdown(context.Background())
	}()

	return svr.Serve(s.listener)
}
