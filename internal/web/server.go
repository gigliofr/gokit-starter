// Package web contiene le rotte HTTP: salute, accesso con sessione in cookie,
// diritti privacy (export, cancellazione, informativa) e la pagina iniziale.
package web

import (
	"context"
	"embed"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/gigliofr/gokit-starter/internal/config"
	"github.com/gigliofr/gokit-starter/internal/store"

	"github.com/gigliofr/gokit/authx/lockout"
	"github.com/gigliofr/gokit/authx/session"
	"github.com/gigliofr/gokit/httpx"
	"github.com/gigliofr/gokit/logx"
	"github.com/gigliofr/gokit/mailx"
	"github.com/gigliofr/gokit/mw"
	"github.com/gigliofr/gokit/notifyx"
	"github.com/gigliofr/gokit/privacyx"
)

//go:embed static
var staticFS embed.FS

const sessionCookie = "session"

type Server struct {
	cfg     config.Config
	st      store.Store
	signer  *session.Signer
	locks   *lockout.Limiter
	mail    mailx.Sender
	ops     *notifyx.Ops
	privacy *privacyx.Registry
}

type Deps struct {
	Config config.Config
	Store  store.Store
	Mail   mailx.Sender
	Ops    *notifyx.Ops
}

func New(d Deps) (*Server, error) {
	signer, err := session.NewSigner(d.Config.Secret, d.Config.Production())
	if err != nil {
		return nil, err
	}
	if d.Mail == nil {
		d.Mail = mailx.Noop{}
	}
	s := &Server{
		cfg:    d.Config,
		st:     d.Store,
		signer: signer,
		locks:  lockout.New(5, 15*time.Minute, 15*time.Minute),
		mail:   d.Mail,
		ops:    d.Ops,
	}
	s.privacy = s.newPrivacyRegistry()
	return s, nil
}

// Handler costruisce il router con tutti i middleware comuni di gokit.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()

	// Salute: /healthz per Coolify, /api/v1/health per Uptime Kuma.
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /api/v1/health", s.handleHealth)

	authLimit := mw.RateLimit(mw.RateLimitOptions{Requests: 10, Window: time.Minute})
	mux.Handle("POST /api/v1/auth/register", authLimit(http.HandlerFunc(s.handleRegister)))
	mux.Handle("POST /api/v1/auth/login", authLimit(http.HandlerFunc(s.handleLogin)))
	mux.HandleFunc("POST /api/v1/auth/logout", s.handleLogout)
	mux.Handle("GET /api/v1/me", s.requireUser(http.HandlerFunc(s.handleMe)))

	// Privacy (GDPR): copia dei dati, cancellazione e informativa.
	mux.Handle("GET /api/v1/me/export", s.requireUser(s.privacy.ExportHandler(s.currentUserID)))
	mux.Handle("DELETE /api/v1/me", authLimit(s.requireUser(http.HandlerFunc(s.handleDeleteAccount))))
	mux.HandleFunc("GET /privacy", s.handlePrivacy)

	static, _ := fs.Sub(staticFS, "static")
	mux.Handle("GET /", http.FileServerFS(static))

	var h http.Handler = mux
	h = session.CSRF(session.CSRFOptions{Secure: s.cfg.Production(), AllowedOrigins: s.cfg.CORSOrigins})(h)
	h = mw.SecurityHeaders(mw.SecurityOptions{
		ContentSecurityPolicy: "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'",
		HSTSMaxAge:            31536000,
	})(h)
	if len(s.cfg.CORSOrigins) > 0 {
		h = mw.CORS(mw.CORSOptions{
			AllowedOrigins:   s.cfg.CORSOrigins,
			AllowedHeaders:   []string{"Content-Type", "X-CSRF-Token"},
			AllowCredentials: true,
		})(h)
	}
	h = logx.Middleware(nil, logx.MiddlewareOptions{SkipPaths: []string{"/healthz", "/api/v1/health"}, TrustProxy: s.cfg.TrustProxy})(h)
	var hooks []mw.PanicHook
	if s.ops != nil {
		hooks = append(hooks, s.ops.PanicHook())
	}
	h = mw.Recover(hooks...)(h)
	if s.cfg.TrustProxy {
		h = mw.RealIP(h)
	}
	return h
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.st.Ping(ctx); err != nil {
		slog.ErrorContext(r.Context(), "health: database non raggiungibile", "err", err)
		httpx.JSON(w, http.StatusServiceUnavailable, map[string]string{"status": "degraded", "db": "down"})
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "ok", "db": "ok", "version": s.cfg.Version})
}
