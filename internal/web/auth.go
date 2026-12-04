package web

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"net/mail"
	"strings"
	"time"

	"github.com/gigliofr/gokit-starter/internal/store"

	"github.com/gigliofr/gokit/authx"
	"github.com/gigliofr/gokit/httpx"
)

type ctxKey struct{}

// requireUser lascia passare solo chi ha una sessione valida di un account attivo.
func (s *Server) requireUser(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, ok := s.signer.Get(r, sessionCookie)
		if !ok {
			httpx.Error(w, http.StatusUnauthorized, "accesso richiesto")
			return
		}
		u, err := s.st.UserByID(r.Context(), id)
		if err != nil || !u.Active {
			s.signer.Clear(w, sessionCookie)
			httpx.Error(w, http.StatusUnauthorized, "accesso richiesto")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
	})
}

func currentUser(ctx context.Context) (store.User, bool) {
	u, ok := ctx.Value(ctxKey{}).(store.User)
	return u, ok
}

func (s *Server) currentUserID(r *http.Request) (string, bool) {
	u, ok := currentUser(r.Context())
	return u.ID, ok
}

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name,omitempty"`
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := httpx.Decode(w, r, &c); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	email := store.NormEmail(c.Email)
	if _, err := mail.ParseAddress(email); err != nil {
		httpx.Error(w, http.StatusBadRequest, "email non valida")
		return
	}
	if len(c.Password) < 10 {
		httpx.Error(w, http.StatusBadRequest, "la password deve avere almeno 10 caratteri")
		return
	}
	hash, err := authx.HashPassword(c.Password)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "errore interno")
		return
	}
	id, err := authx.SecureToken(16)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "errore interno")
		return
	}
	now := time.Now().UTC()
	u := store.User{ID: id, Email: email, Name: strings.TrimSpace(c.Name), PasswordHash: hash, Active: true, CreatedAt: now, UpdatedAt: now}
	if err := s.st.CreateUser(r.Context(), u); err != nil {
		if errors.Is(err, store.ErrDuplicate) {
			httpx.Error(w, http.StatusConflict, "esiste già un account con questa email")
			return
		}
		slog.ErrorContext(r.Context(), "registrazione non riuscita", "err", err)
		httpx.Error(w, http.StatusInternalServerError, "errore interno")
		return
	}
	go func() {
		// Esempio di email transazionale con gokit/mailx (Resend o SMTP da env).
		_ = s.mail.Send(email, "Benvenuto in "+s.cfg.App,
			"Il tuo account è pronto: "+s.cfg.BaseURL, "")
	}()
	s.signer.Set(w, sessionCookie, u.ID, s.cfg.SessionTTL)
	httpx.JSON(w, http.StatusCreated, u)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var c credentials
	if err := httpx.Decode(w, r, &c); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	key := store.NormEmail(c.Email)
	if ok, wait := s.locks.Allowed(key); !ok {
		w.Header().Set("Retry-After", fmt.Sprint(int(math.Ceil(wait.Seconds()))))
		httpx.Error(w, http.StatusTooManyRequests, "troppi tentativi, riprova più tardi")
		return
	}
	u, err := s.st.UserByEmail(r.Context(), key)
	if err != nil || !u.Active || !authx.CheckPassword(u.PasswordHash, c.Password) {
		s.locks.Fail(key)
		httpx.Error(w, http.StatusUnauthorized, "email o password errate")
		return
	}
	s.locks.Reset(key)
	s.signer.Set(w, sessionCookie, u.ID, s.cfg.SessionTTL)
	httpx.JSON(w, http.StatusOK, u)
}

func (s *Server) handleLogout(w http.ResponseWriter, _ *http.Request) {
	s.signer.Clear(w, sessionCookie)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	u, _ := currentUser(r.Context())
	httpx.JSON(w, http.StatusOK, u)
}
