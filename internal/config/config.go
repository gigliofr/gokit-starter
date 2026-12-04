// Package config legge la configurazione dalle variabili d'ambiente.
// Tutte le variabili sono descritte in .env.example.
package config

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/gigliofr/gokit/envx"
)

// AppName è il nome dell'app nei log, negli avvisi e nell'informativa.
// Cambialo quando crei un progetto nuovo (o imposta APP_NAME).
const AppName = "gokit-starter"

// devSecret si usa solo fuori produzione, quando SESSION_SECRET manca.
const devSecret = "solo-sviluppo-locale-cambiami-0123456789abcdef"

type Config struct {
	App         string
	Env         string // development, staging, production
	Version     string
	Port        string
	BaseURL     string // es. https://mia-app.geniuscrafters.it
	MongoURI    string // vuota fuori produzione = archivio in memoria
	MongoDB     string
	Secret      string // firma dei cookie di sessione (minimo 32 caratteri)
	SessionTTL  time.Duration
	TrustProxy  bool // dietro Cloudflare Tunnel: IP reale da CF-Connecting-IP
	CORSOrigins []string
	Privacy     Privacy
}

// Privacy descrive chi tratta i dati, per l'informativa su /privacy.
type Privacy struct {
	ControllerName    string
	ControllerEmail   string
	ControllerAddress string
	ProcessorName     string
	ProcessorEmail    string
	PseudonymSecret   string
}

func (c Config) Production() bool { return c.Env == "production" }

// Load legge l'ambiente. In produzione MONGODB_URI e SESSION_SECRET sono obbligatori.
func Load() (Config, error) {
	c := Config{
		App:         envx.String("APP_NAME", AppName),
		Env:         strings.ToLower(envx.First("ENVIRONMENT", "APP_ENV")),
		Version:     envx.String("APP_VERSION", "dev"),
		Port:        envx.String("PORT", "8080"),
		BaseURL:     strings.TrimRight(envx.String("APP_BASE_URL", "http://localhost:8080"), "/"),
		MongoURI:    envx.First("MONGODB_URI", "MONGO_URL"),
		MongoDB:     envx.String("MONGODB_DB_NAME", ""),
		Secret:      envx.String("SESSION_SECRET", ""),
		SessionTTL:  envx.Duration("SESSION_TTL", 30*24*time.Hour),
		TrustProxy:  envx.Bool("TRUST_PROXY", true),
		CORSOrigins: envx.List("CORS_ALLOWED_ORIGINS", nil),
	}
	if c.Env == "" {
		c.Env = "development"
	}
	if c.MongoDB == "" {
		c.MongoDB = c.App
	}
	c.Privacy = Privacy{
		ControllerName:    envx.String("PRIVACY_CONTROLLER_NAME", ""),
		ControllerEmail:   envx.String("PRIVACY_CONTROLLER_EMAIL", ""),
		ControllerAddress: envx.String("PRIVACY_CONTROLLER_ADDRESS", ""),
		ProcessorName:     envx.String("PRIVACY_PROCESSOR_NAME", ""),
		ProcessorEmail:    envx.String("PRIVACY_PROCESSOR_EMAIL", ""),
		PseudonymSecret:   envx.String("PSEUDONYM_SECRET", ""),
	}

	var missing []string
	if len(c.Secret) < 32 {
		if c.Production() {
			missing = append(missing, "SESSION_SECRET (minimo 32 caratteri)")
		} else {
			c.Secret = devSecret
		}
	}
	if c.MongoURI == "" && c.Production() {
		missing = append(missing, "MONGODB_URI")
	}
	if len(missing) > 0 {
		return c, fmt.Errorf("configurazione incompleta per la produzione: %s", strings.Join(missing, ", "))
	}
	if c.Privacy.PseudonymSecret == "" {
		c.Privacy.PseudonymSecret = c.Secret
	}
	if c.SessionTTL <= 0 {
		return c, errors.New("SESSION_TTL deve essere positivo")
	}
	return c, nil
}
