// Package store contiene i dati dell'app. C'è un'implementazione MongoDB per
// la produzione e una in memoria per lo sviluppo e i test: aggiungi qui le
// tue collezioni seguendo lo stesso schema.
package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/gigliofr/gokit/privacyx"
)

var (
	ErrNotFound  = errors.New("non trovato")
	ErrDuplicate = errors.New("già esistente")
)

type User struct {
	ID           string    `bson:"_id" json:"id"`
	Email        string    `bson:"email" json:"email"`
	Name         string    `bson:"name" json:"name"`
	PasswordHash string    `bson:"password_hash" json:"-"`
	Active       bool      `bson:"active" json:"active"`
	CreatedAt    time.Time `bson:"created_at" json:"created_at"`
	UpdatedAt    time.Time `bson:"updated_at" json:"updated_at"`
}

// Store è tutto ciò che il resto dell'app sa dei dati.
type Store interface {
	CreateUser(ctx context.Context, u User) error
	UserByID(ctx context.Context, id string) (User, error)
	UserByEmail(ctx context.Context, email string) (User, error)
	UpdateUser(ctx context.Context, u User) error
	Ping(ctx context.Context) error
	Close(ctx context.Context) error
}

// Retention sono i tempi di conservazione automatica (indici TTL su MongoDB),
// mostrati anche nell'informativa. Esempio:
//
//	{Collection: "audit_logs", Field: "created_at", After: 365 * 24 * time.Hour,
//	 Reason: "Il registro serve a ricostruire chi ha fatto cosa nell'ultimo anno."}
var Retention = []privacyx.Retention{}

// NormEmail è la forma con cui le email vengono salvate e cercate.
func NormEmail(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
