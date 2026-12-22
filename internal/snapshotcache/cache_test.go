package snapshotcache

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

// TestRetentionChecksWeightsAndRecency verifies immutable values, eviction, oversize and error retries.
func TestRetentionChecksWeightsAndRecency(t *testing.T) {
	cache := New[string](2, 4)
	var calls int
	load := func(key, value string, weight int64, failure error) (string, bool, error) {
		return cache.Load(t.Context(), key, func() (string, int64, error) { calls++; return value, weight, failure })
	}
	for _, item := range []struct {
		key, value string
		weight     int64
		hit        bool
	}{
		{"a", "first", 2, false}, {"b", "second", 2, false}, {"a", "ignored", 2, true},
		{"c", "third", 2, false}, {"a", "ignored", 2, true}, {"b", "reloaded", 2, false},
		{"large", "oversized", 5, false}, {"large", "oversized", 5, false},
	} {
		got, hit, err := load(item.key, item.value, item.weight, nil)
		require.NoError(t, err)
		require.Equal(t, item.hit, hit)
		if hit {
			require.Equal(t, "first", got)
		} else {
			require.Equal(t, item.value, got)
		}
	}
	require.Equal(t, 6, calls)
	failure := errors.New("load failed")
	_, _, err := load("failed", "bad", 1, failure)
	require.ErrorIs(t, err, failure)
	got, hit, err := load("failed", "recovered", 1, nil)
	require.NoError(t, err)
	require.False(t, hit)
	require.Equal(t, "recovered", got)
	cache.Close()
	_, _, err = load("a", "bad", 1, nil)
	require.ErrorIs(t, err, ErrClosed)
}

// TestConcurrentLoadSharesOneComputation verifies both concurrent and subsequently cached observations.
func TestConcurrentLoadSharesOneComputation(t *testing.T) {
	cache := New[string](2, 4)
	entered, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	var group sync.WaitGroup
	results := make(chan string, 8)
	for range 8 {
		group.Go(func() {
			value, _, err := cache.Load(t.Context(), "snapshot", func() (string, int64, error) {
				if calls.Add(1) == 1 {
					close(entered)
				}
				<-release
				return "same", 1, nil
			})
			if err != nil {
				results <- err.Error()
			} else {
				results <- value
			}
		})
	}
	<-entered
	close(release)
	group.Wait()
	close(results)
	for result := range results {
		require.Equal(t, "same", result)
	}
	require.Equal(t, int32(1), calls.Load())
}

type observedContext struct {
	context.Context
	once    sync.Once
	waiting chan struct{}
}

// Done exposes when a waiter has reached the shared computation boundary.
func (ctx *observedContext) Done() <-chan struct{} {
	ctx.once.Do(func() { close(ctx.waiting) })
	return ctx.Context.Done()
}

// TestCanceledLeaderDoesNotPoisonWaiter verifies retry with the healthy waiter's own live loader.
func TestCanceledLeaderDoesNotPoisonWaiter(t *testing.T) {
	cache := New[string](1, 4)
	ctx, cancel := context.WithCancel(t.Context())
	entered, release := make(chan struct{}), make(chan struct{})
	owner := make(chan error, 1)
	go func() {
		_, _, err := cache.Load(ctx, "same", func() (string, int64, error) { close(entered); <-release; return "abandoned", 1, nil })
		owner <- err
	}()
	<-entered
	waiterCtx := &observedContext{Context: t.Context(), waiting: make(chan struct{})}
	waiter := make(chan string, 1)
	go func() {
		value, _, err := cache.Load(waiterCtx, "same", func() (string, int64, error) { return "healthy", 1, nil })
		if err != nil {
			waiter <- err.Error()
		} else {
			waiter <- value
		}
	}()
	<-waiterCtx.waiting
	cancel()
	close(release)
	require.ErrorIs(t, <-owner, context.Canceled)
	require.Equal(t, "healthy", <-waiter)
}

// TestWaiterCancellationAndClose preserve independent cancellation and owner shutdown.
func TestWaiterCancellationAndClose(t *testing.T) {
	for _, closeOwner := range []bool{false, true} {
		cache := New[string](1, 1)
		entered, release := make(chan struct{}), make(chan struct{})
		owner := make(chan error, 1)
		go func() {
			_, _, err := cache.Load(t.Context(), "same", func() (string, int64, error) { close(entered); <-release; return "x", 1, nil })
			owner <- err
		}()
		<-entered
		ctx, cancel := context.WithCancel(t.Context())
		waitCtx := &observedContext{Context: ctx, waiting: make(chan struct{})}
		waiter := make(chan error, 1)
		go func() { _, _, err := cache.Load(waitCtx, "same", nil); waiter <- err }()
		<-waitCtx.waiting
		cancel()
		require.ErrorIs(t, <-waiter, context.Canceled)
		if closeOwner {
			cache.Close()
		}
		close(release)
		err := <-owner
		if closeOwner {
			require.ErrorIs(t, err, ErrClosed)
		} else {
			require.NoError(t, err)
		}
	}
}
