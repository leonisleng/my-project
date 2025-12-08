package cache

import (
	"context"
	"sync"
)

// SingleFlight prevents duplicate function calls for the same key
// When multiple goroutines request the same key simultaneously,
// only one will actually execute the function, others will wait and share the result
type SingleFlight struct {
	mu    sync.Mutex
	calls map[string]*call
}

type call struct {
	wg    sync.WaitGroup
	val   any
	err   error
	count int // number of waiters
}

// NewSingleFlight creates a new SingleFlight instance
func NewSingleFlight() *SingleFlight {
	return &SingleFlight{
		calls: make(map[string]*call),
	}
}

// Do executes the function for the given key
// If there's already an in-flight call for this key, it waits for that call to complete
// and returns the same result
func (sf *SingleFlight) Do(key string, fn func() (any, error)) (any, error, bool) {
	sf.mu.Lock()

	if c, ok := sf.calls[key]; ok {
		c.count++
		sf.mu.Unlock()
		c.wg.Wait()
		return c.val, c.err, true // true = shared result
	}

	c := &call{count: 1}
	c.wg.Add(1)
	sf.calls[key] = c
	sf.mu.Unlock()

	c.val, c.err = fn()
	c.wg.Done()

	sf.mu.Lock()
	delete(sf.calls, key)
	sf.mu.Unlock()

	return c.val, c.err, false // false = fresh result
}

// DoWithContext is like Do but respects context cancellation
func (sf *SingleFlight) DoWithContext(ctx context.Context, key string, fn func() (any, error)) (any, error, bool) {
	sf.mu.Lock()

	if c, ok := sf.calls[key]; ok {
		c.count++
		sf.mu.Unlock()

		// Wait with context
		done := make(chan struct{})
		go func() {
			c.wg.Wait()
			close(done)
		}()

		select {
		case <-done:
			return c.val, c.err, true
		case <-ctx.Done():
			return nil, ctx.Err(), true
		}
	}

	c := &call{count: 1}
	c.wg.Add(1)
	sf.calls[key] = c
	sf.mu.Unlock()

	// Execute with potential context cancellation check
	resultCh := make(chan struct{})
	go func() {
		c.val, c.err = fn()
		close(resultCh)
	}()

	select {
	case <-resultCh:
		c.wg.Done()
		sf.mu.Lock()
		delete(sf.calls, key)
		sf.mu.Unlock()
		return c.val, c.err, false
	case <-ctx.Done():
		// Note: the goroutine will still complete, but we return early
		// The result will be available for other waiters
		go func() {
			<-resultCh
			c.wg.Done()
			sf.mu.Lock()
			delete(sf.calls, key)
			sf.mu.Unlock()
		}()
		return nil, ctx.Err(), false
	}
}

// Forget removes a key from the in-flight map
// This allows the next call to Do to execute the function again
func (sf *SingleFlight) Forget(key string) {
	sf.mu.Lock()
	delete(sf.calls, key)
	sf.mu.Unlock()
}

// Stats returns the number of in-flight calls
func (sf *SingleFlight) Stats() int {
	sf.mu.Lock()
	defer sf.mu.Unlock()
	return len(sf.calls)
}
