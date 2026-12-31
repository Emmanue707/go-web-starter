package auth

import (
	"context"
	"errors"
	"sync"
	"time"
)

var ErrBusy = errors.New("password hashing busy, try again")

type ConcurrencyLimiter struct {
	sem       chan struct{}
	wait      time.Duration
	mu        sync.Mutex
	inUsePeak int
	inUse     int
}

func NewConcurrencyLimiter(max int, waitTimeout time.Duration) *ConcurrencyLimiter {
	if max < 1 {
		max = 1
	}
	return &ConcurrencyLimiter{
		sem:  make(chan struct{}, max),
		wait: waitTimeout,
	}
}

func (l *ConcurrencyLimiter) Acquire(ctx context.Context) error {
	if l.wait <= 0 {
		select {
		case l.sem <- struct{}{}:
			l.trackEnter()
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	timer := time.NewTimer(l.wait)
	defer timer.Stop()
	select {
	case l.sem <- struct{}{}:
		l.trackEnter()
		return nil
	case <-timer.C:
		return ErrBusy
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (l *ConcurrencyLimiter) Release() {
	l.mu.Lock()
	l.inUse--
	l.mu.Unlock()
	<-l.sem
}

func (l *ConcurrencyLimiter) trackEnter() {
	l.mu.Lock()
	l.inUse++
	if l.inUse > l.inUsePeak {
		l.inUsePeak = l.inUse
	}
	l.mu.Unlock()
}

func (l *ConcurrencyLimiter) InUse() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.inUse
}

func (l *ConcurrencyLimiter) MaxObservedConcurrency() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.inUsePeak
}

func (l *ConcurrencyLimiter) Capacity() int {
	return cap(l.sem)
}
