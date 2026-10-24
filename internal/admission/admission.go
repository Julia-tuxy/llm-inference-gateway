// Package admission implements bounded-queue admission control.
//
// The gateway admits at most Limit requests concurrently. Requests beyond that
// wait in a bounded FIFO queue for at most MaxWait. When the queue is full, or
// a request has waited too long, it is shed immediately with HTTP 429 instead
// of being forwarded to an already saturated vLLM fleet, where it would only
// lengthen every replica's scheduler queue and push up TTFT for everyone.
package admission

import (
	"container/list"
	"context"
	"errors"
	"sync"
	"time"
)

var (
	// ErrQueueFull means the waiting queue is at capacity.
	ErrQueueFull = errors.New("admission queue full")
	// ErrQueueTimeout means the request waited MaxWait without a slot.
	ErrQueueTimeout = errors.New("admission queue wait exceeded")
	// ErrNoCapacity means the limit is zero (no routable backends).
	ErrNoCapacity = errors.New("no serving capacity")
)

// Controller is a concurrency limiter with a bounded FIFO wait queue. The
// limit may change at runtime, e.g. as replicas join or leave.
type Controller struct {
	maxQueue int
	maxWait  time.Duration

	mu       sync.Mutex
	limit    int
	inflight int
	queue    list.List // of *waiter
}

type waiter struct {
	ready   chan struct{}
	granted bool
}

// New creates a Controller.
func New(limit, maxQueue int, maxWait time.Duration) *Controller {
	return &Controller{limit: limit, maxQueue: maxQueue, maxWait: maxWait}
}

// Acquire admits the caller or returns an error explaining why it was shed.
// On success the returned release func must be called exactly once.
func (c *Controller) Acquire(ctx context.Context) (release func(), err error) {
	c.mu.Lock()
	if c.limit <= 0 {
		c.mu.Unlock()
		return nil, ErrNoCapacity
	}
	if c.inflight < c.limit && c.queue.Len() == 0 {
		c.inflight++
		c.mu.Unlock()
		return c.releaser(), nil
	}
	if c.queue.Len() >= c.maxQueue {
		c.mu.Unlock()
		return nil, ErrQueueFull
	}
	w := &waiter{ready: make(chan struct{})}
	el := c.queue.PushBack(w)
	c.mu.Unlock()

	timer := time.NewTimer(c.maxWait)
	defer timer.Stop()
	select {
	case <-w.ready:
		return c.releaser(), nil
	case <-timer.C:
		err = ErrQueueTimeout
	case <-ctx.Done():
		err = ctx.Err()
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	if w.granted {
		// A slot was handed over while we were timing out.
		if err == ErrQueueTimeout {
			return c.releaser(), nil
		}
		c.inflight--
		c.dispatchLocked()
		return nil, err
	}
	c.queue.Remove(el)
	return nil, err
}

func (c *Controller) releaser() func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			c.mu.Lock()
			c.inflight--
			c.dispatchLocked()
			c.mu.Unlock()
		})
	}
}

// dispatchLocked hands free slots to queued waiters in FIFO order.
func (c *Controller) dispatchLocked() {
	for c.inflight < c.limit && c.queue.Len() > 0 {
		w := c.queue.Remove(c.queue.Front()).(*waiter)
		w.granted = true
		c.inflight++
		close(w.ready)
	}
}

// SetLimit changes the concurrency limit, waking queued requests if it grew.
func (c *Controller) SetLimit(n int) {
	c.mu.Lock()
	c.limit = n
	c.dispatchLocked()
	c.mu.Unlock()
}

// Stats is a snapshot of the controller state.
type Stats struct {
	Limit, Inflight, Queued int
}

// Stats returns the current state.
func (c *Controller) Stats() Stats {
	c.mu.Lock()
	defer c.mu.Unlock()
	return Stats{Limit: c.limit, Inflight: c.inflight, Queued: c.queue.Len()}
}
