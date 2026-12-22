// Package snapshotcache coordinates bounded immutable computations keyed by complete snapshots.
package snapshotcache

import (
	"container/list"
	"context"
	"errors"
	"sync"
)

// ErrClosed indicates that the resource owner has stopped admitting computations.
var ErrClosed = errors.New("snapshot cache is closed")

type entry[T any] struct {
	key    string
	value  T
	weight int64
}
type flight[T any] struct {
	done  chan struct{}
	value T
	err   error
}

// Cache retains immutable values. Loaders must not return reader leases or mutable shared objects.
type Cache[T any] struct {
	mu            sync.Mutex
	entries       map[string]*list.Element
	order         list.List
	flights       map[string]*flight[T]
	capacity      int
	limit, weight int64
	closed        bool
}

// New creates a cache bounded by both entry count and caller-reported retained weight.
func New[T any](capacity int, weightLimit int64) *Cache[T] {
	return &Cache[T]{entries: make(map[string]*list.Element), flights: make(map[string]*flight[T]), capacity: max(1, capacity), limit: max(1, weightLimit)}
}

// Load coalesces identical computations while preserving each waiter's cancellation.
// A healthy waiter retries after a canceled leader using its own loader and live lease.
func (cache *Cache[T]) Load(ctx context.Context, key string, loader func() (T, int64, error)) (T, bool, error) {
	var zero T
	for {
		if err := ctx.Err(); err != nil {
			return zero, false, err
		}
		cache.mu.Lock()
		if cache.closed {
			cache.mu.Unlock()
			return zero, false, ErrClosed
		}
		if item := cache.entries[key]; item != nil {
			cache.order.MoveToFront(item)
			value := item.Value.(entry[T]).value
			cache.mu.Unlock()
			return value, true, ctx.Err()
		}
		if pending := cache.flights[key]; pending != nil {
			cache.mu.Unlock()
			value, err := cache.wait(ctx, pending)
			if ctx.Err() == nil && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
				continue
			}
			return value, err == nil, err
		}
		pending := &flight[T]{done: make(chan struct{})}
		cache.flights[key] = pending
		cache.mu.Unlock()
		value, weight, err := loader()
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		cache.mu.Lock()
		if cache.closed {
			err = ErrClosed
		}
		if err == nil {
			cache.retain(key, value, max(1, weight))
		}
		pending.value, pending.err = value, err
		delete(cache.flights, key)
		close(pending.done)
		cache.mu.Unlock()
		if err != nil {
			return value, false, err
		}
		return value, false, nil
	}
}

// wait returns a completed immutable value without retaining the producer's loader.
func (cache *Cache[T]) wait(ctx context.Context, pending *flight[T]) (T, error) {
	var zero T
	select {
	case <-ctx.Done():
		return zero, ctx.Err()
	case <-pending.done:
	}
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	cache.mu.Lock()
	defer cache.mu.Unlock()
	if cache.closed {
		return zero, ErrClosed
	}
	return pending.value, pending.err
}

// retain evicts least-recently-used values; an oversized result remains available to active waiters.
func (cache *Cache[T]) retain(key string, value T, weight int64) {
	if weight > cache.limit {
		return
	}
	for len(cache.entries) >= cache.capacity || cache.weight+weight > cache.limit {
		oldest := cache.order.Back()
		item := oldest.Value.(entry[T])
		delete(cache.entries, item.key)
		cache.weight -= item.weight
		cache.order.Remove(oldest)
	}
	cache.entries[key] = cache.order.PushFront(entry[T]{key: key, value: value, weight: weight})
	cache.weight += weight
}

// Close releases retained values and rejects subsequent loads, including pending publications.
func (cache *Cache[T]) Close() {
	cache.mu.Lock()
	defer cache.mu.Unlock()
	cache.closed = true
	clear(cache.entries)
	cache.order.Init()
	cache.weight = 0
}
