// gokit-starter: base per le nuove app Go di geniuscrafters.it.
// Collega già tutti i pacchetti comuni di gokit: log JSON mascherati, sessione
// in cookie con CSRF, blocco dopo troppi tentativi, email, avvisi Telegram,
// MongoDB con indici e TTL, diritti privacy e informativa.
package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/gigliofr/gokit-starter/internal/config"
	"github.com/gigliofr/gokit-starter/internal/store"
	"github.com/gigliofr/gokit-starter/internal/web"

	"github.com/gigliofr/gokit/envx"
	"github.com/gigliofr/gokit/httpx"
	"github.com/gigliofr/gokit/logx"
	"github.com/gigliofr/gokit/mailx"
	"github.com/gigliofr/gokit/notifyx"
)

func main() {
	if err := run(); err != nil {
		slog.Error("avvio non riuscito", "err", err)
		os.Exit(1)
	}
}

func run() error {
	_ = envx.LoadDotEnv(".env") // solo in sviluppo: in produzione le variabili arrivano da Coolify
	cfg, err := config.Load()
	logx.Setup(cfg.App) // JSON in produzione, email/IP/token mascherati
	if err != nil {
		return err
	}
	ops := notifyx.OpsFromEnv(cfg.App) // avvisi su Telegram (OPS_TELEGRAM_*)
	defer ops.Flush()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var st store.Store
	if cfg.MongoURI == "" {
		slog.Warn("MONGODB_URI non impostato: dati in memoria (solo sviluppo)")
		st = store.NewMemory()
	} else {
		cctx, cancel := context.WithTimeout(ctx, 20*time.Second)
		ms, err := store.NewMongo(cctx, cfg.MongoURI, cfg.MongoDB, cfg.App)
		cancel()
		if err != nil {
			ops.Error("mongo-init", "avvio fallito: MongoDB non raggiungibile", err)
			return err
		}
		slog.Info("connesso a MongoDB", "database", cfg.MongoDB)
		st = ms
	}
	defer func() {
		cctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = st.Close(cctx)
	}()
	ops.Watch(ctx, "MongoDB", time.Minute, st.Ping)

	mail, mailInfo := mailx.FromEnv(mailx.Options{SubjectPrefix: "[" + cfg.App + "] "})
	slog.Info("email: " + mailInfo)

	srv, err := web.New(web.Deps{Config: cfg, Store: st, Mail: mail, Ops: ops})
	if err != nil {
		return err
	}
	httpSrv := httpx.NewServer(":"+cfg.Port, srv.Handler())
	slog.Info("in ascolto", "addr", ":"+cfg.Port, "env", cfg.Env, "version", cfg.Version)
	ops.Started(cfg.Version)
	if err := httpx.Run(ctx, httpSrv, 10*time.Second); err != nil {
		ops.Error("server", "server HTTP arrestato per errore", err)
		return err
	}
	ops.Stopping("arresto richiesto")
	return nil
}
