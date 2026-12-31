package cache

import (
	"context"
	"testing"
	"time"
)

func TestMemoryTTLExpiry(t *testing.T) {
	m := NewMemory(10, 10*time.Millisecond)
	defer m.Close()
	ctx := context.Background()
	m.Set(ctx, "k", []byte("v"), 20*time.Millisecond)
	if _, ok := m.Get(ctx, "k"); !ok {
		t.Fatal("expected hit")
	}
	time.Sleep(30 * time.Millisecond)
	if _, ok := m.Get(ctx, "k"); ok {
		t.Fatal("expected expiry")
	}
}

func TestMemoryLRUEviction(t *testing.T) {
	m := NewMemory(2, time.Hour)
	defer m.Close()
	ctx := context.Background()
	m.Set(ctx, "a", []byte("1"), time.Hour)
	m.Set(ctx, "b", []byte("2"), time.Hour)
	m.Set(ctx, "c", []byte("3"), time.Hour)
	if _, ok := m.Get(ctx, "a"); ok {
		t.Fatal("expected a evicted")
	}
	if m.Len() != 2 {
		t.Fatalf("len = %d, want 2", m.Len())
	}
}
