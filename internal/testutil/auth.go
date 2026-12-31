package testutil

import (
	"context"
	"database/sql"
	"testing"

	"github.com/Emmanue707/go-web-starter/internal/auth"
	"github.com/Emmanue707/go-web-starter/internal/config"
	"github.com/Emmanue707/go-web-starter/internal/users"
)

func CreateUser(t *testing.T, sqlDB *sql.DB, cfg *config.Config, email, password string) int64 {
	t.Helper()
	limiter := auth.NewConcurrencyLimiter(4, 0)
	hasher := auth.NewHasher(auth.DefaultParams(19456), limiter)
	hash, err := hasher.Hash(context.Background(), password)
	if err != nil {
		t.Fatal(err)
	}
	store := users.NewStore(sqlDB, cfg)
	id, err := store.Create(context.Background(), email, hash)
	if err != nil {
		t.Fatal(err)
	}
	return id
}
