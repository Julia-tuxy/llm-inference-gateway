package proxy

import (
	"testing"
	"time"
)

func TestSSEEventsCountsAcrossSplitReads(t *testing.T) {
	stream := "data: {\"a\":1}\n\ndata: {\"a\":2}\n\ndata: {\"a\":3}\n\ndata: [DONE]\n\n"
	for split := 1; split < len(stream); split++ {
		var e sseEvents
		e.observe([]byte(stream[:split]))
		e.observe([]byte(stream[split:]))
		if e.n != 3 {
			t.Fatalf("split at %d: counted %d events, want 3", split, e.n)
		}
	}
}

func TestSSEEventsTPOT(t *testing.T) {
	var e sseEvents
	e.observe([]byte("data: {}\n\n"))
	if e.tpot() != 0 {
		t.Fatal("one event must give no TPOT")
	}
	time.Sleep(20 * time.Millisecond)
	e.observe([]byte("data: {}\n\ndata: {}\n\n"))
	// 3 events over >=20ms: mean gap >= 10ms.
	if got := e.tpot(); got < 10*time.Millisecond || got > 200*time.Millisecond {
		t.Fatalf("tpot %v", got)
	}
}
