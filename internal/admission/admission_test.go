package admission

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

func TestImmediateAdmission(t *testing.T) {
	c := New(2, 0, time.Second)
	r1, err := c.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	r2, err := c.Acquire(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Acquire(context.Background()); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("got %v, want ErrQueueFull", err)
	}
	r1()
	r1() // idempotent
	if s := c.Stats(); s.Inflight != 1 {
		t.Fatalf("inflight %d", s.Inflight)
	}
	r2()
}

func TestQueueTimeout(t *testing.T) {
	c := New(1, 1, 50*time.Millisecond)
	r, _ := c.Acquire(context.Background())
	defer r()
	start := time.Now()
	if _, err := c.Acquire(context.Background()); !errors.Is(err, ErrQueueTimeout) {
		t.Fatalf("got %v", err)
	}
	if el := time.Since(start); el < 50*time.Millisecond || el > 500*time.Millisecond {
		t.Fatalf("waited %v", el)
	}
	if s := c.Stats(); s.Queued != 0 {
		t.Fatalf("timed-out waiter left in queue: %+v", s)
	}
}

func TestFIFOHandoff(t *testing.T) {
	c := New(1, 10, 5*time.Second)
	hold, _ := c.Acquire(context.Background())

	var mu sync.Mutex
	var order []int
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r, err := c.Acquire(context.Background())
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			order = append(order, i)
			mu.Unlock()
			r()
		}(i)
		// Make enqueue order deterministic.
		for c.Stats().Queued != i+1 {
			time.Sleep(time.Millisecond)
		}
	}
	hold()
	wg.Wait()
	for i, v := range order {
		if v != i {
			t.Fatalf("not FIFO: %v", order)
		}
	}
}

func TestSetLimitWakesWaiters(t *testing.T) {
	c := New(1, 5, 5*time.Second)
	hold, _ := c.Acquire(context.Background())
	defer hold()
	done := make(chan error, 1)
	go func() {
		r, err := c.Acquire(context.Background())
		if r != nil {
			r()
		}
		done <- err
	}()
	for c.Stats().Queued != 1 {
		time.Sleep(time.Millisecond)
	}
	c.SetLimit(2)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("waiter not woken by SetLimit")
	}
}

func TestContextCancelLeavesQueue(t *testing.T) {
	c := New(1, 5, 5*time.Second)
	hold, _ := c.Acquire(context.Background())
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := c.Acquire(ctx)
		done <- err
	}()
	for c.Stats().Queued != 1 {
		time.Sleep(time.Millisecond)
	}
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatalf("got %v", err)
	}
	hold()
	if s := c.Stats(); s.Inflight != 0 || s.Queued != 0 {
		t.Fatalf("leaked state: %+v", s)
	}
}

func TestZeroLimitFailsFast(t *testing.T) {
	c := New(0, 10, time.Second)
	if _, err := c.Acquire(context.Background()); !errors.Is(err, ErrNoCapacity) {
		t.Fatalf("got %v", err)
	}
}

func TestConcurrentStress(t *testing.T) {
	c := New(8, 1000, 5*time.Second)
	var wg sync.WaitGroup
	var mu sync.Mutex
	max := 0
	cur := 0
	for i := 0; i < 500; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r, err := c.Acquire(context.Background())
			if err != nil {
				t.Error(err)
				return
			}
			mu.Lock()
			cur++
			if cur > max {
				max = cur
			}
			mu.Unlock()
			time.Sleep(100 * time.Microsecond)
			mu.Lock()
			cur--
			mu.Unlock()
			r()
		}()
	}
	wg.Wait()
	if max > 8 {
		t.Fatalf("limit exceeded: %d", max)
	}
	if s := c.Stats(); s.Inflight != 0 || s.Queued != 0 {
		t.Fatalf("leaked state: %+v", s)
	}
}
