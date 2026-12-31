package session_test

import (
	"context"
	"testing"
	"time"

	"github.com/Emmanue707/go-web-starter/internal/session"
	"github.com/Emmanue707/go-web-starter/internal/testutil"
)

func TestAnonymousSessionRoundTrip(t *testing.T) {
	sqlDB, cfg := testutil.SQLiteMemory(t)
	store := session.NewStore(sqlDB, cfg)
	ctx := context.Background()
	tok, csrf1, err := store.Create(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var count int
	if err := sqlDB.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&count); err != nil || count != 1 {
		t.Fatalf("sessions count=%d err=%v", count, err)
	}
	rec, csrf2, err := store.Lookup(ctx, tok)
	if err != nil || rec == nil || csrf2 != csrf1 {
		t.Fatalf("lookup tok=%q rec=%v csrf1=%q csrf2=%q err=%v", tok, rec, csrf1, csrf2, err)
	}
}

func TestSessionLifecycle(t *testing.T) {
	sqlDB, cfg := testutil.SQLiteMemory(t)
	cfg.SessionAbsoluteTTL = time.Hour
	store := session.NewStore(sqlDB, cfg)
	ctx := context.Background()

	uid := testutil.CreateUser(t, sqlDB, cfg, "session@test.local", "password123")
	tok, csrf1, err := store.Create(ctx, &uid)
	if err != nil || tok == "" || csrf1 == "" {
		t.Fatalf("create: %v", err)
	}
	rec, csrf2, err := store.Lookup(ctx, tok)
	if err != nil || rec == nil || !rec.UserID.Valid || rec.UserID.Int64 != uid {
		t.Fatalf("lookup: rec=%v err=%v", rec, err)
	}
	if csrf2 == "" {
		t.Fatal("missing csrf")
	}
	newTok, _, err := store.Rotate(ctx, tok, uid)
	if err != nil || newTok == tok {
		t.Fatalf("rotate: %v", err)
	}
	if rec2, _, _ := store.Lookup(ctx, tok); rec2 != nil {
		t.Fatal("old token should be invalid")
	}
	if err := store.DeleteToken(ctx, newTok); err != nil {
		t.Fatal(err)
	}
}
