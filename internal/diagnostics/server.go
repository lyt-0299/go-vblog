package diagnostics

import (
	"context"
	"crypto/subtle"
	"fmt"
	"net"
	"net/http"
	"net/http/pprof"
	"strings"
	"time"
)

// Config 把诊断端口与业务端口分开。Token 必须由 Secret 引用注入，不能写进仓库。
type Config struct {
	Addr  string
	Token string
}

// NewHandler 使用私有 ServeMux 注册 pprof，避免 import net/http/pprof 后意外污染全局 DefaultServeMux。
func NewHandler(cfg Config) (http.Handler, error) {
	if len(strings.TrimSpace(cfg.Token)) < 16 {
		return nil, fmt.Errorf("diagnostics token must contain at least 16 characters")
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

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authorization := r.Header.Get("Authorization")
		if !strings.HasPrefix(authorization, "Bearer ") {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		provided := strings.TrimPrefix(authorization, "Bearer ")
		if subtle.ConstantTimeCompare([]byte(provided), []byte(cfg.Token)) != 1 {
			w.Header().Set("WWW-Authenticate", "Bearer")
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	}), nil
}

type Server struct {
	cfg      Config
	http     *http.Server
	listener net.Listener
}

func NewServer(cfg Config) *Server {
	if cfg.Addr == "" {
		cfg.Addr = "127.0.0.1:6060"
	}
	return &Server{cfg: cfg}
}

// Init 先显式 Listen，让端口占用等启动错误能够返回给生命周期管理器。
func (s *Server) Init(context.Context) error {
	handler, err := NewHandler(s.cfg)
	if err != nil {
		return err
	}
	listener, err := net.Listen("tcp", s.cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen diagnostics %s: %w", s.cfg.Addr, err)
	}
	s.listener = listener
	s.http = &http.Server{
		Handler:           handler,
		ReadHeaderTimeout: 3 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	go func() {
		// Serve 的非关闭错误应由应用日志/错误通道接收；教学版本保留最小生命周期接口。
		_ = s.http.Serve(listener)
	}()
	return nil
}

func (s *Server) Destroy(ctx context.Context) error {
	if s.http == nil {
		return nil
	}
	if err := s.http.Shutdown(ctx); err != nil {
		return fmt.Errorf("shutdown diagnostics server: %w", err)
	}
	return nil
}
