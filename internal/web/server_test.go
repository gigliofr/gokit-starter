package web

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/gigliofr/gokit-starter/internal/config"
	"github.com/gigliofr/gokit-starter/internal/store"
)

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func newClient(t *testing.T, privacy config.Privacy) (*client, *store.Memory) {
	t.Helper()
	st := store.NewMemory()
	cfg := config.Config{App: "test-app", Env: "test", Secret: strings.Repeat("s", 32), SessionTTL: time.Hour, BaseURL: "http://example.test", Privacy: privacy}
	if cfg.Privacy.PseudonymSecret == "" {
		cfg.Privacy.PseudonymSecret = cfg.Secret
	}
	srv, err := New(Deps{Config: cfg, Store: st})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	jar, _ := cookiejar.New(nil)
	c := &client{t: t, base: ts.URL, http: &http.Client{Jar: jar}}
	c.do("GET", "/healthz", "") // imposta il cookie csrf_token
	return c, st
}

func (c *client) do(method, path, body string) (*http.Response, map[string]any) {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.base+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", c.base)
	u, _ := url.Parse(c.base)
	for _, ck := range c.http.Jar.Cookies(u) {
		if ck.Name == "csrf_token" {
			req.Header.Set("X-CSRF-Token", ck.Value)
		}
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(res.Body).Decode(&out)
	return res, out
}

func TestHealth(t *testing.T) {
	c, _ := newClient(t, config.Privacy{})
	if res, body := c.do("GET", "/api/v1/health", ""); res.StatusCode != 200 || body["db"] != "ok" {
		t.Fatalf("health: %d %v", res.StatusCode, body)
	}
}

func TestRegisterLoginExportDelete(t *testing.T) {
	c, st := newClient(t, config.Privacy{})

	if res, _ := c.do("GET", "/api/v1/me", ""); res.StatusCode != 401 {
		t.Fatalf("senza sessione: atteso 401, ottenuto %d", res.StatusCode)
	}
	res, body := c.do("POST", "/api/v1/auth/register", `{"email":"Mario@Example.com","password":"una-password-lunga"}`)
	if res.StatusCode != 201 || body["email"] != "mario@example.com" || body["password_hash"] != nil {
		t.Fatalf("registrazione: %d %v", res.StatusCode, body)
	}
	if res, _ := c.do("POST", "/api/v1/auth/register", `{"email":"mario@example.com","password":"una-password-lunga"}`); res.StatusCode != 409 {
		t.Fatalf("doppione: atteso 409, ottenuto %d", res.StatusCode)
	}
	if res, _ := c.do("GET", "/api/v1/me", ""); res.StatusCode != 200 {
		t.Fatalf("me dopo registrazione: %d", res.StatusCode)
	}

	res, _ = c.do("GET", "/api/v1/me/export", "")
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Disposition"), `attachment; filename="dati-test-app-`) {
		t.Fatalf("export: %d %q", res.StatusCode, res.Header.Get("Content-Disposition"))
	}

	c.do("POST", "/api/v1/auth/logout", "")
	if res, _ := c.do("GET", "/api/v1/me", ""); res.StatusCode != 401 {
		t.Fatalf("dopo logout: atteso 401, ottenuto %d", res.StatusCode)
	}
	if res, _ := c.do("POST", "/api/v1/auth/login", `{"email":"mario@example.com","password":"sbagliata"}`); res.StatusCode != 401 {
		t.Fatalf("password errata: atteso 401, ottenuto %d", res.StatusCode)
	}
	if res, _ := c.do("POST", "/api/v1/auth/login", `{"email":"mario@example.com","password":"una-password-lunga"}`); res.StatusCode != 200 {
		t.Fatalf("login: %d", res.StatusCode)
	}

	if res, _ := c.do("DELETE", "/api/v1/me", `{"password":"una-password-lunga"}`); res.StatusCode != 200 {
		t.Fatalf("cancellazione: %d", res.StatusCode)
	}
	if _, err := st.UserByEmail(t.Context(), "mario@example.com"); err == nil {
		t.Fatal("l'email originale non deve più esistere")
	}
	if res, _ := c.do("POST", "/api/v1/auth/login", `{"email":"mario@example.com","password":"una-password-lunga"}`); res.StatusCode != 401 {
		t.Fatalf("login dopo cancellazione: atteso 401, ottenuto %d", res.StatusCode)
	}
}

func TestLockout(t *testing.T) {
	c, _ := newClient(t, config.Privacy{})
	c.do("POST", "/api/v1/auth/register", `{"email":"a@example.com","password":"una-password-lunga"}`)
	for i := 0; i < 5; i++ {
		c.do("POST", "/api/v1/auth/login", `{"email":"a@example.com","password":"no"}`)
	}
	if res, _ := c.do("POST", "/api/v1/auth/login", `{"email":"a@example.com","password":"una-password-lunga"}`); res.StatusCode != 429 {
		t.Fatalf("dopo 5 errori: atteso 429, ottenuto %d", res.StatusCode)
	}
}

func TestCSRFBlocksMissingToken(t *testing.T) {
	c, _ := newClient(t, config.Privacy{})
	req, _ := http.NewRequest("POST", c.base+"/api/v1/auth/logout", nil)
	req.Header.Set("Origin", c.base)
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 403 {
		t.Fatalf("POST senza token CSRF: atteso 403, ottenuto %d", res.StatusCode)
	}
}

func TestPrivacyPage(t *testing.T) {
	c, _ := newClient(t, config.Privacy{})
	if res, _ := c.do("GET", "/privacy", ""); res.StatusCode != 503 {
		t.Fatalf("senza titolare: atteso 503, ottenuto %d", res.StatusCode)
	}
	c, _ = newClient(t, config.Privacy{ControllerName: "Mario Rossi", ControllerEmail: "privacy@example.com"})
	req, _ := http.NewRequest("GET", c.base+"/privacy", nil)
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	buf := new(strings.Builder)
	_, _ = io.Copy(buf, res.Body)
	if res.StatusCode != 200 || !strings.Contains(buf.String(), "Mario Rossi") {
		t.Fatalf("informativa: %d", res.StatusCode)
	}
}

func TestStaticIndex(t *testing.T) {
	c, _ := newClient(t, config.Privacy{})
	req, _ := http.NewRequest("GET", c.base+"/", nil)
	res, err := c.http.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 || !strings.HasPrefix(res.Header.Get("Content-Type"), "text/html") {
		t.Fatalf("pagina iniziale: %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
}
