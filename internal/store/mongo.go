package store

import (
	"context"
	"errors"
	"time"

	"github.com/gigliofr/gokit/mongox"
	"go.mongodb.org/mongo-driver/bson"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"
)

// Mongo salva i dati su MongoDB Atlas (un progetto Atlas per ogni app).
type Mongo struct {
	client *mongo.Client
	db     *mongo.Database
}

// NewMongo si collega, crea gli indici e i TTL di conservazione.
func NewMongo(ctx context.Context, uri, dbName, app string) (*Mongo, error) {
	client, err := mongox.Connect(ctx, uri, mongox.WithAppName(app))
	if err != nil {
		return nil, err
	}
	m := &Mongo{client: client, db: client.Database(dbName)}
	if err := mongox.EnsureIndexes(ctx, m.db, mongox.Indexes{
		"users": {{Keys: bson.D{{Key: "email", Value: 1}}, Options: options.Index().SetUnique(true)}},
	}); err != nil {
		mongox.Disconnect(client, 5*time.Second)
		return nil, err
	}
	if len(Retention) > 0 {
		if err := mongox.EnsureRetention(ctx, m.db, Retention...); err != nil {
			mongox.Disconnect(client, 5*time.Second)
			return nil, err
		}
	}
	return m, nil
}

func (m *Mongo) users() *mongo.Collection { return m.db.Collection("users") }

func (m *Mongo) CreateUser(ctx context.Context, u User) error {
	u.Email = NormEmail(u.Email)
	_, err := m.users().InsertOne(ctx, u)
	if mongo.IsDuplicateKeyError(err) {
		return ErrDuplicate
	}
	return err
}

func (m *Mongo) one(ctx context.Context, filter bson.M) (User, error) {
	var u User
	err := m.users().FindOne(ctx, filter).Decode(&u)
	if errors.Is(err, mongo.ErrNoDocuments) {
		return User{}, ErrNotFound
	}
	return u, err
}

func (m *Mongo) UserByID(ctx context.Context, id string) (User, error) {
	return m.one(ctx, bson.M{"_id": id})
}

func (m *Mongo) UserByEmail(ctx context.Context, email string) (User, error) {
	return m.one(ctx, bson.M{"email": NormEmail(email)})
}

func (m *Mongo) UpdateUser(ctx context.Context, u User) error {
	u.Email = NormEmail(u.Email)
	res, err := m.users().ReplaceOne(ctx, bson.M{"_id": u.ID}, u)
	if mongo.IsDuplicateKeyError(err) {
		return ErrDuplicate
	}
	if err == nil && res.MatchedCount == 0 {
		return ErrNotFound
	}
	return err
}

func (m *Mongo) Ping(ctx context.Context) error { return mongox.Ping(ctx, m.client) }

func (m *Mongo) Close(ctx context.Context) error { return m.client.Disconnect(ctx) }
