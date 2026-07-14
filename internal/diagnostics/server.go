package diagnostics

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"strings"
	"sync"
	"time"
	"unicode"
)

const minTokenBytes = 16

// NewHandler builds an authenticated pprof handler on a private ServeMux.
// It deliberately avoids importing net/http/pprof for its DefaultServeMux side effect.
func NewHandler(token string) (http.Handler, error) {
	if len(token) < minTokenBytes {
		return nil, fmt.Errorf("diagnostics token must contain at least %d bytes", minTokenBytes)
	}
	if strings.IndexFunc(token, unicode.IsSpace) >= 0 {
		return nil, errors.New("diagnostics token must not contain whitespace")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	for _, name := range []string{"allocs", "block", "goroutine", "heap", "mutex", "threadcreate"} {
		mux.Handle("/debug/pprof/"+name, pprof.Handler(name))
	}

	// Compare fixed-size digests so an attacker-controlled token length does not
	// change the comparison loop. Network isolation and TLS remain separate controls.
	want := sha256.Sum256([]byte(token))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		provided, bearer := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		got := sha256.Sum256([]byte(provided))
		if !bearer || subtle.ConstantTimeCompare(got[:], want[:]) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		mux.ServeHTTP(w, r)
	}), nil
}

// Server owns the diagnostics listener, HTTP server and Serve goroutine.
type Server struct {
	mu       sync.RWMutex
	addr     string
	handler  http.Handler
	log      *slog.Logger
	listener net.Listener
	server   *http.Server
	serveErr chan error
}

func NewServer(addr, token string, log *slog.Logger) (*Server, error) {
	handler, err := NewHandler(token)
	if err != nil {
		return nil, err
	}
	if log == nil {
		log = slog.Default()
	}
	return &Server{addr: addr, handler: handler, log: log}, nil
}

// Init listens synchronously so an occupied or invalid address fails application startup.
func (s *Server) Init(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("start diagnostics server: %w", err)
	}
	listener, err := net.Listen("tcp", s.addr)
	if err != nil {
		return fmt.Errorf("listen diagnostics on %s: %w", s.addr, err)
	}

	server := &http.Server{
		Handler:           s.handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	serveErr := make(chan error, 1)

	s.mu.Lock()
	if s.server != nil {
		s.mu.Unlock()
		_ = listener.Close()
		return errors.New("diagnostics server is already running")
	}
	s.listener = listener
	s.server = server
	s.serveErr = serveErr
	s.mu.Unlock()

	go func() {
		err := server.Serve(listener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			s.log.Error("diagnostics server stopped unexpectedly", "addr", listener.Addr(), "error", err)
		}
		serveErr <- err
	}()
	return nil
}

// Addr returns the bound address; for 127.0.0.1:0 it exposes the selected test port.
func (s *Server) Addr() string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if s.listener != nil {
		return s.listener.Addr().String()
	}
	return s.addr
}

// Destroy stops accepting new requests and waits for Serve to exit.
func (s *Server) Destroy(ctx context.Context) error {
	s.mu.Lock()
	server := s.server
	serveErr := s.serveErr
	s.server = nil
	s.listener = nil
	s.serveErr = nil
	s.mu.Unlock()
	if server == nil {
		return nil
	}

	shutdownErr := server.Shutdown(ctx)
	if shutdownErr != nil {
		// Shutdown may time out while a profile request is still active. Close makes
		// the component honor the caller's final resource-release decision.
		shutdownErr = errors.Join(shutdownErr, server.Close())
	}

	var runErr error
	select {
	case runErr = <-serveErr:
		if errors.Is(runErr, http.ErrServerClosed) {
			runErr = nil
		}
	case <-ctx.Done():
		runErr = fmt.Errorf("wait for diagnostics server: %w", ctx.Err())
	}
	if shutdownErr != nil {
		shutdownErr = fmt.Errorf("shutdown diagnostics server: %w", shutdownErr)
	}
	if runErr != nil {
		runErr = fmt.Errorf("serve diagnostics: %w", runErr)
	}
	return errors.Join(shutdownErr, runErr)
}
