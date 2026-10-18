package proxy

import (
	"net/http"
	"strconv"
	"strings"
	"time"
)

// TimeoutHeader carries a request's remaining time budget. Clients may send
// it as a Go duration ("30s", "1500ms") or as plain seconds ("30", "0.5").
// The gateway rewrites it to the *remaining* budget in milliseconds when
// forwarding, so chained gateways and backends see a consistent deadline.
const TimeoutHeader = "X-Request-Timeout"

// StatusClientClosed is the (nginx-style) status recorded when the client
// goes away before the response completes. It is never sent on the wire.
const StatusClientClosed = 499

// requestTimeout determines the effective timeout for r: the client value if
// present and valid, else def, always capped at max.
func requestTimeout(r *http.Request, def, max time.Duration) time.Duration {
	d := def
	if v := strings.TrimSpace(r.Header.Get(TimeoutHeader)); v != "" {
		if parsed, ok := parseTimeout(v); ok && parsed > 0 {
			d = parsed
		}
	}
	if max > 0 && d > max {
		d = max
	}
	return d
}

func parseTimeout(v string) (time.Duration, bool) {
	if d, err := time.ParseDuration(v); err == nil {
		return d, true
	}
	if f, err := strconv.ParseFloat(v, 64); err == nil {
		return time.Duration(f * float64(time.Second)), true
	}
	return 0, false
}

// setRemaining writes the time left until deadline into h.
func setRemaining(h http.Header, deadline time.Time) {
	ms := time.Until(deadline).Milliseconds()
	if ms < 1 {
		ms = 1
	}
	h.Set(TimeoutHeader, strconv.FormatInt(ms, 10)+"ms")
}
