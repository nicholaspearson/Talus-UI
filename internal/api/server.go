// Package api implements the REST + SSE backend-for-frontend.
package api

import (
	"io/fs"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/nickpearson/talos-ui/internal/auth"
	"github.com/nickpearson/talos-ui/internal/store"
	"github.com/nickpearson/talos-ui/internal/talos"
)

// Server wires the talos client, store, and auth manager into an http.Handler.
type Server struct {
	client talos.Client
	store  *store.Store
	auth   *auth.Manager
	log    *slog.Logger
	static fs.FS // SPA assets; may be nil
}

// New constructs a Server.
func New(client talos.Client, st *store.Store, am *auth.Manager, log *slog.Logger, static fs.FS) *Server {
	return &Server{client: client, store: st, auth: am, log: log, static: static}
}

// requestTimeout bounds non-streaming API calls.
const requestTimeout = 30 * time.Second

// Handler returns the root handler with all routes and middleware attached.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// auth (not gated)
	mux.HandleFunc("POST /api/v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	mux.HandleFunc("GET /api/v1/auth/me", s.handleMe)

	// gated API
	g := func(pattern string, h http.HandlerFunc, stream bool) {
		mux.Handle(pattern, s.guard(h, stream))
	}
	g("GET /api/v1/status", s.handleStatus, false)
	g("POST /api/v1/talosconfig", s.handleUploadTalosconfig, false)
	g("PUT /api/v1/context", s.handleSetContext, false)

	g("GET /api/v1/nodes", s.handleNodes, false)
	g("GET /api/v1/members", s.handleMembers, false)
	g("GET /api/v1/nodes/{node}", s.handleNodeDetail, false)
	g("GET /api/v1/nodes/{node}/services", s.handleNodeServices, false)
	g("POST /api/v1/nodes/{node}/services/{id}/{action}", s.handleServiceAction, false)
	g("GET /api/v1/nodes/{node}/processes", s.handleProcesses, false)
	g("GET /api/v1/nodes/{node}/containers", s.handleContainers, false)
	g("POST /api/v1/nodes/{node}/containers/restart", s.handleRestartContainer, false)
	g("GET /api/v1/nodes/{node}/logs-containers", s.handleLogsContainers, false)

	g("GET /api/v1/etcd/members", s.handleEtcdMembers, false)
	g("GET /api/v1/etcd/status", s.handleEtcdStatus, false)
	g("GET /api/v1/etcd/alarms", s.handleEtcdAlarms, false)
	g("POST /api/v1/etcd/action", s.handleEtcdAction, false)
	g("POST /api/v1/etcd/remove-member", s.handleEtcdRemoveMember, false)
	g("GET /api/v1/etcd/snapshot", s.handleEtcdSnapshot, true)

	g("GET /api/v1/config", s.handleGetConfig, false)
	g("POST /api/v1/config/apply", s.handleApplyConfig, false)

	g("POST /api/v1/nodes/{node}/reboot", s.handleReboot, false)
	g("POST /api/v1/nodes/{node}/shutdown", s.handleShutdown, false)
	g("POST /api/v1/nodes/{node}/upgrade", s.handleUpgrade, false)
	g("POST /api/v1/nodes/{node}/rollback", s.handleRollback, false)
	g("POST /api/v1/nodes/{node}/reset", s.handleReset, false)
	g("POST /api/v1/nodes/{node}/bootstrap", s.handleBootstrap, false)

	g("GET /api/v1/kubeconfig", s.handleKubeconfig, false)
	g("GET /api/v1/audit", s.handleAudit, false)
	g("GET /api/v1/files", s.handleListFiles, false)
	g("GET /api/v1/files/content", s.handleReadFile, true)

	// SSE streams (gated, no timeout)
	g("GET /api/v1/stream/logs", s.handleStreamLogs, true)
	g("GET /api/v1/stream/dmesg", s.handleStreamDmesg, true)
	g("GET /api/v1/stream/events", s.handleStreamEvents, true)
	g("GET /api/v1/stream/health", s.handleStreamHealth, true)

	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})

	// API fallthrough → 404 JSON instead of SPA HTML
	mux.HandleFunc("/api/", func(w http.ResponseWriter, _ *http.Request) {
		writeErr(w, http.StatusNotFound, "not_found", "no such endpoint")
	})

	if s.static != nil {
		mux.Handle("/", s.spaHandler())
	}

	return s.securityHeaders(mux)
}

// guard enforces auth (and CSRF on mutations) and applies request timeouts.
func (s *Server) guard(next http.HandlerFunc, stream bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := s.auth.Check(r); err != nil {
			code := http.StatusUnauthorized
			kind := "unauthorized"
			if err != auth.ErrUnauthorized {
				code, kind = http.StatusForbidden, "csrf"
			}
			writeErr(w, code, kind, err.Error())
			return
		}
		if !stream {
			ctx, cancel := contextWithTimeout(r, requestTimeout)
			defer cancel()
			r = r.WithContext(ctx)
		}
		next(w, r)
	})
}

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		// style-src allows inline styles injected by the bundled editor; no inline scripts.
		h.Set("Content-Security-Policy",
			"default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; worker-src 'self' blob:; frame-ancestors 'none'")
		next.ServeHTTP(w, r)
	})
}

// spaHandler serves embedded static files, falling back to index.html so the
// client router can handle deep links.
func (s *Server) spaHandler() http.Handler {
	fileServer := http.FileServerFS(s.static)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(r.URL.Path, "/")
		if p == "" {
			p = "index.html"
		}
		if _, err := fs.Stat(s.static, p); err != nil {
			r2 := r.Clone(r.Context())
			r2.URL.Path = "/"
			fileServer.ServeHTTP(w, r2)
			return
		}
		if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		fileServer.ServeHTTP(w, r)
	})
}
