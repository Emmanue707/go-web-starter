package notes_test

import (
	"context"
	"testing"

	"github.com/Emmanue707/go-web-starter/internal/cache"
	"github.com/Emmanue707/go-web-starter/internal/clock"
	"github.com/Emmanue707/go-web-starter/internal/notes"
	"github.com/Emmanue707/go-web-starter/internal/testutil"
)

func TestNotesCRUDAndCache(t *testing.T) {
	clock.InitLocal()
	sqlDB, cfg := testutil.SQLiteMemory(t)
	mem := cache.NewMemory(100, 0)
	defer mem.Close()
	svc := notes.NewService(sqlDB, cfg, mem)
	ctx := context.Background()

	userID := testutil.CreateUser(t, sqlDB, cfg, "notes-crud@test.local", "password123")
	id, err := svc.Create(ctx, userID, "t", "body")
	if err != nil {
		t.Fatal(err)
	}
	c1, err := svc.Count(ctx, userID, "")
	if err != nil || c1 != 1 {
		t.Fatalf("count=%d err=%v", c1, err)
	}
	c2, err := svc.Count(ctx, userID, "")
	if err != nil || c2 != 1 {
		t.Fatalf("cached count=%d", c2)
	}
	list, pg, err := svc.ListOffset(ctx, userID, "", 1, 20)
	if err != nil || len(list) != 1 || pg.Total != 1 {
		t.Fatalf("list len=%d total=%d err=%v", len(list), pg.Total, err)
	}
	if err := svc.Delete(ctx, userID, id); err != nil {
		t.Fatal(err)
	}
	c3, err := svc.Count(ctx, userID, "")
	if err != nil || c3 != 0 {
		t.Fatalf("after delete count=%d", c3)
	}
}
