package cache

import (
	"container/list"
	"context"
	"sync"
	"time"
)

type Memory struct {
	mu      sync.Mutex
	max     int
	items   map[string]*list.Element
	order   *list.List
	entries map[string]*memEntry
	stop    chan struct{}
	done    chan struct{}
}

type memEntry struct {
	key      string
	value    []byte
	expires  time.Time
	noExpiry bool
}

func NewMemory(maxEntries int, sweepInterval time.Duration) *Memory {
	if maxEntries < 1 {
		maxEntries = 5000
	}
	if sweepInterval <= 0 {
		sweepInterval = time.Minute
	}
	m := &Memory{
		max:     maxEntries,
		items:   make(map[string]*list.Element),
		order:   list.New(),
		entries: make(map[string]*memEntry),
		stop:    make(chan struct{}),
		done:    make(chan struct{}),
	}
	go m.sweepLoop(sweepInterval)
	return m
}

func (m *Memory) Get(_ context.Context, key string) ([]byte, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	el, ok := m.items[key]
	if !ok {
		return nil, false
	}
	e := el.Value.(*memEntry)
	if !e.noExpiry && time.Now().After(e.expires) {
		m.removeElement(el)
		return nil, false
	}
	m.order.MoveToFront(el)
	out := make([]byte, len(e.value))
	copy(out, e.value)
	return out, true
}

func (m *Memory) Set(_ context.Context, key string, value []byte, ttl time.Duration) {
	m.mu.Lock()
	defer m.mu.Unlock()
	val := make([]byte, len(value))
	copy(val, value)
	e := &memEntry{key: key, value: val}
	if ttl <= 0 {
		e.noExpiry = true
	} else {
		e.expires = time.Now().Add(ttl)
	}
	if el, ok := m.items[key]; ok {
		el.Value = e
		m.order.MoveToFront(el)
		m.entries[key] = e
		return
	}
	for m.order.Len() >= m.max {
		m.removeElement(m.order.Back())
	}
	el := m.order.PushFront(e)
	m.items[key] = el
	m.entries[key] = e
}

func (m *Memory) Delete(_ context.Context, key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if el, ok := m.items[key]; ok {
		m.removeElement(el)
	}
}

func (m *Memory) DeletePrefix(_ context.Context, prefix string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var kill []*list.Element
	for el := m.order.Front(); el != nil; el = el.Next() {
		e := el.Value.(*memEntry)
		if len(e.key) >= len(prefix) && e.key[:len(prefix)] == prefix {
			kill = append(kill, el)
		}
	}
	for _, el := range kill {
		m.removeElement(el)
	}
}

func (m *Memory) Close() {
	close(m.stop)
	<-m.done
}

func (m *Memory) removeElement(el *list.Element) {
	e := el.Value.(*memEntry)
	delete(m.items, e.key)
	delete(m.entries, e.key)
	m.order.Remove(el)
}

func (m *Memory) sweepLoop(interval time.Duration) {
	defer close(m.done)
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-m.stop:
			return
		case <-t.C:
			m.sweepExpired()
		}
	}
}

func (m *Memory) sweepExpired() {
	now := time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	var kill []*list.Element
	for el := m.order.Front(); el != nil; el = el.Next() {
		e := el.Value.(*memEntry)
		if !e.noExpiry && now.After(e.expires) {
			kill = append(kill, el)
		}
	}
	for _, el := range kill {
		m.removeElement(el)
	}
}

func (m *Memory) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.order.Len()
}
