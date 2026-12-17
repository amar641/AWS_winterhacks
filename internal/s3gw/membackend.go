package s3gw

import (
	"context"
	"strconv"
	"sync"
)

// MemBackend keeps files in memory. For tests and local trials only.
type MemBackend struct {
	mu sync.Mutex
	n  int
	m  map[string][]byte
}

func (b *MemBackend) Put(_ context.Context, _ string, data []byte) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.m == nil {
		b.m = map[string][]byte{}
	}
	b.n++
	id := "mem-" + strconv.Itoa(b.n)
	b.m[id] = append([]byte(nil), data...)
	return id, nil
}

func (b *MemBackend) Get(_ context.Context, id string) ([]byte, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	d, ok := b.m[id]
	if !ok {
		return nil, ErrNotFound
	}
	return d, nil
}

func (b *MemBackend) Delete(_ context.Context, id string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.m, id)
	return nil
}

// Len is how many files are held.
func (b *MemBackend) Len() int { b.mu.Lock(); defer b.mu.Unlock(); return len(b.m) }
