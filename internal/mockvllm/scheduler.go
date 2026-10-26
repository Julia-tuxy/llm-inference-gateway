package mockvllm

import (
	"container/list"
	"context"
	"sync"
)

// scheduler mimics vLLM's first-come-first-served admission into the running
// batch: a waiting sequence starts only when there is a free sequence slot
// *and* enough free KV-cache blocks for it. Because admission is FCFS, a long
// prompt at the head of the queue blocks shorter requests behind it, exactly
// the head-of-line effect that makes queue depth a useful routing signal.
//
// For simplicity a sequence reserves KV cache for prompt + max_tokens up
// front; real vLLM allocates blocks incrementally and preempts on exhaustion,
// which produces the same queueing behaviour at saturation.
type scheduler struct {
	maxSeqs int
	kvCap   int // tokens; 0 = unlimited

	mu      sync.Mutex
	running int
	kvUsed  int
	queue   list.List // of *seq
}

type seq struct {
	need     int
	ready    chan struct{}
	admitted bool
}

func (s *scheduler) fits(need int) bool {
	return s.running < s.maxSeqs && (s.kvCap == 0 || s.kvUsed+need <= s.kvCap)
}

// admit blocks until the sequence is scheduled or ctx is done.
func (s *scheduler) admit(ctx context.Context, need int) (release func(), err error) {
	if s.kvCap > 0 && need > s.kvCap {
		need = s.kvCap
	}
	s.mu.Lock()
	if s.queue.Len() == 0 && s.fits(need) {
		s.start(need)
		s.mu.Unlock()
		return s.releaser(need), nil
	}
	q := &seq{need: need, ready: make(chan struct{})}
	el := s.queue.PushBack(q)
	s.mu.Unlock()

	select {
	case <-q.ready:
		return s.releaser(need), nil
	case <-ctx.Done():
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if q.admitted {
		s.finish(need)
	} else {
		s.queue.Remove(el)
		s.dispatch() // the head may have changed
	}
	return nil, ctx.Err()
}

func (s *scheduler) start(need int) {
	s.running++
	s.kvUsed += need
}

func (s *scheduler) finish(need int) {
	s.running--
	s.kvUsed -= need
	s.dispatch()
}

func (s *scheduler) releaser(need int) func() {
	var once sync.Once
	return func() {
		once.Do(func() {
			s.mu.Lock()
			s.finish(need)
			s.mu.Unlock()
		})
	}
}

// dispatch admits queued sequences in FCFS order while the head fits.
func (s *scheduler) dispatch() {
	for s.queue.Len() > 0 {
		q := s.queue.Front().Value.(*seq)
		if !s.fits(q.need) {
			return
		}
		s.queue.Remove(s.queue.Front())
		q.admitted = true
		s.start(q.need)
		close(q.ready)
	}
}

func (s *scheduler) stats() (running, waiting, kvUsed int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running, s.queue.Len(), s.kvUsed
}
