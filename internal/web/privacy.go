package web

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/gigliofr/gokit-starter/internal/store"

	"github.com/gigliofr/gokit/authx"
	"github.com/gigliofr/gokit/httpx"
	"github.com/gigliofr/gokit/privacyx"
)

// newPrivacyRegistry elenca dove vivono i dati di un utente. Ogni nuova
// collezione con dati personali va aggiunta qui: una voce Export (diritto
// di accesso, art. 15/20) e una Erase (cancellazione, art. 17).
func (s *Server) newPrivacyRegistry() *privacyx.Registry {
	reg := privacyx.New(s.cfg.App)
	reg.Export("profilo", func(ctx context.Context, id string) (any, error) {
		return s.st.UserByID(ctx, id) // PasswordHash ha json:"-"
	})
	// L'account si anonimizza per ultimo: se un passo fallisce l'utente può riprovare.
	reg.Erase("profilo", func(ctx context.Context, id string) error {
		u, err := s.st.UserByID(ctx, id)
		if err != nil {
			return err
		}
		alias := s.pseudonym(id)
		u.Name = alias
		u.Email = alias + "@eliminato.invalid"
		u.PasswordHash = ""
		u.Active = false
		u.UpdatedAt = time.Now().UTC()
		return s.st.UpdateUser(ctx, u)
	})
	return reg
}

func (s *Server) pseudonym(id string) string {
	return privacyx.Pseudonym(s.cfg.Privacy.PseudonymSecret, "utente", id)
}

func (s *Server) handleDeleteAccount(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Password string `json:"password"`
	}
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	u, _ := currentUser(r.Context())
	if !authx.CheckPassword(u.PasswordHash, req.Password) {
		httpx.Error(w, http.StatusUnauthorized, "password errata")
		return
	}
	report, err := s.privacy.EraseAll(r.Context(), u.ID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "eliminazione non completata, riprova")
		return
	}
	s.signer.Clear(w, sessionCookie)
	httpx.JSON(w, http.StatusOK, map[string]any{"ok": true, "completed": report.Completed})
}

func (s *Server) handlePrivacy(w http.ResponseWriter, _ *http.Request) {
	p := s.policy()
	if err := p.Validate(); err != nil {
		http.Error(w, "informativa non ancora configurata: imposta PRIVACY_CONTROLLER_NAME e PRIVACY_CONTROLLER_EMAIL", http.StatusServiceUnavailable)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_ = privacyx.RenderPolicy(w, p)
}

// policy è l'informativa (artt. 13-14 GDPR). Rivedi i testi per ogni app:
// dati raccolti, finalità e destinatari cambiano da progetto a progetto.
func (s *Server) policy() privacyx.Policy {
	c := s.cfg.Privacy
	p := privacyx.Policy{
		App:        s.cfg.App,
		URL:        s.cfg.BaseURL,
		Controller: privacyx.Party{Name: c.ControllerName, Email: c.ControllerEmail, Address: c.ControllerAddress},
		Data:       []string{"Nome ed email", "Password (conservata solo in forma cifrata con bcrypt)", "Log tecnici con email e indirizzi IP mascherati"},
		Purposes: []privacyx.Purpose{
			{What: "Fornire il servizio e gestire l'account", LegalBasis: "Esecuzione del contratto (art. 6.1.b GDPR)"},
			{What: "Sicurezza, prevenzione degli abusi e diagnosi dei malfunzionamenti", LegalBasis: "Legittimo interesse (art. 6.1.f)"},
		},
		Recipients: []privacyx.Recipient{
			{Name: "MongoDB Inc. (Atlas)", Role: "Database", Country: "UE (verifica la regione del cluster)", Safeguards: "Accordo sul trattamento dei dati e clausole contrattuali standard"},
			{Name: "Cloudflare Inc.", Role: "Rete e protezione del sito", Country: "UE/USA", Safeguards: "EU-US Data Privacy Framework e clausole contrattuali standard"},
			{Name: "Grafana Labs", Role: "Log tecnici (dati personali mascherati)", Country: "UE", Safeguards: "Accordo sul trattamento dei dati"},
		},
		Retention: []privacyx.RetentionText{
			{What: "Account", Period: "Fino alla cancellazione dell'account; i dati di contatto vengono cancellati subito."},
			{What: "Sessione di accesso", Period: fmt.Sprintf("%d giorni dall'ultimo accesso", int(s.cfg.SessionTTL.Hours()/24))},
		},
		Cookies: []privacyx.Cookie{
			{Name: sessionCookie, Purpose: "Mantenere l'accesso (cookie HttpOnly firmato)", Duration: fmt.Sprintf("%d giorni", int(s.cfg.SessionTTL.Hours()/24)), Technical: true},
			{Name: "csrf_token", Purpose: "Proteggere i moduli da richieste contraffatte", Duration: "Sessione", Technical: true},
		},
		ExportURL: s.cfg.BaseURL + "/api/v1/me/export",
		DeleteURL: s.cfg.BaseURL + "/#account",
		UpdatedAt: "1 gennaio 2027",
	}
	if c.ProcessorName != "" {
		p.Processor = &privacyx.Party{Name: c.ProcessorName, Email: c.ProcessorEmail}
	}
	for _, rt := range store.Retention {
		p.Retention = append(p.Retention, privacyx.RetentionText{
			What:   rt.Collection,
			Period: fmt.Sprintf("%d giorni, poi cancellazione automatica. %s", int(rt.After.Hours()/24), rt.Reason),
		})
	}
	return p
}
