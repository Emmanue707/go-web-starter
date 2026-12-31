package auth

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestHashVerify(t *testing.T) {
	l := NewConcurrencyLimiter(2, time.Second)
	h := NewHasher(DefaultParams(19456), l)
	ctx := context.Background()
	enc, err := h.Hash(ctx, "correct horse battery staple")
	if err != nil {
		t.Fatal(err)
	}
	ok, err := h.Verify(ctx, "correct horse battery staple", enc)
	if err != nil || !ok {
		t.Fatalf("verify ok=%v err=%v", ok, err)
	}
	ok, err = h.Verify(ctx, "wrong", enc)
	if err != nil || ok {
		t.Fatalf("wrong password ok=%v err=%v", ok, err)
	}
}

func TestConcurrentLimiterNeverExceedsCapacity(t *testing.T) {
	const capacity = 2
	l := NewConcurrencyLimiter(capacity, 2*time.Second)
	var wg sync.WaitGroup
	var peakErr sync.Mutex
	var sawOverflow bool
	record := func(inUse int) {
		if inUse <= capacity {
			return
		}
		peakErr.Lock()
		sawOverflow = true
		peakErr.Unlock()
	}
	const goroutines = 48
	const rounds = 5
	for round := 0; round < rounds; round++ {
		for i := 0; i < goroutines; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				ctx := context.Background()
				if err := l.Acquire(ctx); err != nil {
					return
				}
				record(l.InUse())
				time.Sleep(time.Millisecond)
				l.Release()
			}()
		}
	}
	wg.Wait()
	if sawOverflow {
		t.Fatalf("InUse exceeded capacity %d during run", capacity)
	}
	if got := l.MaxObservedConcurrency(); got > capacity {
		t.Fatalf("max concurrent %d exceeds capacity %d", got, capacity)
	}
	if got := l.InUse(); got != 0 {
		t.Fatalf("inUse after wait = %d want 0", got)
	}
}

func TestHasherReturnsBusy(t *testing.T) {
	l := NewConcurrencyLimiter(1, 20*time.Millisecond)
	h := NewHasher(DefaultParams(19456), l)
	ctx := context.Background()
	if err := l.Acquire(ctx); err != nil {
		t.Fatal(err)
	}
	defer l.Release()
	_, err := h.Hash(ctx, "password")
	if err != ErrBusy {
		t.Fatalf("err=%v want busy", err)
	}
}
