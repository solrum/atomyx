package device

import (
	"context"
	"sync"
)

// flightGroup runs one call at a time for each key. A caller that
// arrives while a call for its key is running waits for that call and
// shares its result, and a caller for another key never waits for it.
// Waiting honors the caller's context.
type flightGroup[V any] struct {
	mu    sync.Mutex
	calls map[string]*flight[V]
}

type flight[V any] struct {
	done chan struct{}
	val  V
	// abandoned is true when the call that ran was cut short by its own
	// caller's context, so its result says nothing about the key and a
	// waiter must run the work itself.
	abandoned bool
}

// do returns the result of fn for key. When another call for the same
// key is running it waits for it instead, and returns the context's
// error if ctx ends first.
func (g *flightGroup[V]) do(ctx context.Context, key string, fn func() V) (V, error) {
	for {
		g.mu.Lock()
		if g.calls == nil {
			g.calls = make(map[string]*flight[V])
		}
		running, ok := g.calls[key]
		if !ok {
			break
		}
		g.mu.Unlock()
		select {
		case <-running.done:
			if running.abandoned {
				continue
			}
			return running.val, nil
		case <-ctx.Done():
			var zero V
			return zero, ctx.Err()
		}
	}
	own := &flight[V]{done: make(chan struct{})}
	g.calls[key] = own
	g.mu.Unlock()

	defer func() {
		own.abandoned = ctx.Err() != nil
		g.mu.Lock()
		delete(g.calls, key)
		g.mu.Unlock()
		close(own.done)
	}()
	own.val = fn()
	return own.val, nil
}
