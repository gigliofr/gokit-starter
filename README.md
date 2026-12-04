# gokit-starter

Base per le nuove app Go di geniuscrafters.it. Chi parte da qui eredita già
pronti log, sicurezza, sessioni, email, avvisi, privacy e monitoraggio, tutti
presi da [gokit](https://github.com/gigliofr/gokit).

## Creare un progetto nuovo

```sh
go install golang.org/x/tools/cmd/gonew@latest
gonew github.com/gigliofr/gokit-starter github.com/gigliofr/mia-app
cd mia-app
```

`gonew` copia il modello e rinomina il modulo. Poi:

1. In `internal/config/config.go` cambia `AppName`.
2. In `internal/web/static/index.html` cambia il titolo, o sostituisci la cartella con il tuo frontend.
3. Rivedi i testi dell'informativa in `internal/web/privacy.go`: dati, finalità e destinatari cambiano da app ad app.
4. `cp .env.example .env` e avvia con `go run .`. Senza `MONGODB_URI` i dati restano in memoria.

## Cosa c'è già

| Funzione | Dove | Pacchetto gokit |
|----------|------|-----------------|
| Log JSON in produzione, email/IP/token mascherati, request ID | `main.go`, `web/server.go` | `logx` |
| Configurazione da variabili d'ambiente, `.env` in sviluppo | `internal/config` | `envx` |
| MongoDB Atlas con indici e conservazione automatica (TTL) | `internal/store` | `mongox`, `privacyx.Retention` |
| Registrazione, accesso, uscita con sessione in cookie HttpOnly firmato | `web/auth.go` | `authx`, `authx/session` |
| Protezione CSRF su tutte le richieste che modificano dati | `web/server.go` | `authx/session.CSRF` |
| Blocco dopo 5 tentativi errati, limite di richieste per IP | `web/auth.go`, `web/server.go` | `authx/lockout`, `mw.RateLimit` |
| Header di sicurezza, CSP, HSTS, recupero dai panic | `web/server.go` | `mw` |
| Email transazionali (Resend o SMTP) | `main.go` | `mailx` |
| Avvisi su Telegram: avvio, arresto, errori, MongoDB giù | `main.go` | `notifyx` |
| Export dei dati, cancellazione con pseudonimo, informativa `/privacy` | `web/privacy.go` | `privacyx` |
| `/healthz` e `/api/v1/health` con controllo del database | `web/server.go` | `httpx` |
| Arresto ordinato su SIGTERM | `main.go` | `httpx.Run` |

## API di esempio

| Metodo | Percorso | Note |
|--------|----------|------|
| GET | `/healthz`, `/api/v1/health` | 503 se il database non risponde |
| POST | `/api/v1/auth/register` | `{"email","password","name"}` (password ≥ 10 caratteri) |
| POST | `/api/v1/auth/login` | `{"email","password"}` |
| POST | `/api/v1/auth/logout` | |
| GET | `/api/v1/me` | utente corrente |
| GET | `/api/v1/me/export` | copia dei propri dati in JSON |
| DELETE | `/api/v1/me` | `{"password"}`: anonimizza e disattiva l'account |
| GET | `/privacy` | informativa (artt. 13-14 GDPR) |

Le richieste che modificano dati devono rimandare il cookie `csrf_token`
nell'intestazione `X-CSRF-Token`: vedi `internal/web/static/app.js`.

## Aggiungere dati

1. Aggiungi tipo e metodi in `internal/store` (interfaccia, `Memory`, `Mongo`).
2. Se contengono dati personali, registra export e cancellazione in `newPrivacyRegistry`.
3. Se vanno cancellati dopo un certo tempo, aggiungi una regola a `store.Retention`:
   diventa un indice TTL e compare da sola nell'informativa.

## Messa online

Dockerfile multi-stage (anche arm64), utente non root e healthcheck; CI su
GitHub Actions con gofmt, vet, test con race detector, govulncheck e build
dell'immagine. La procedura completa (Atlas, Coolify, Cloudflare Tunnel,
backup, Uptime Kuma, Grafana) è in [deploy/COOLIFY.md](deploy/COOLIFY.md).
