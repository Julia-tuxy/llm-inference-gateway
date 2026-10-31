// Package proxy implements the OpenAI-compatible streaming reverse proxy.
package proxy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/Julia-tuxy/llm-inference-gateway/internal/admission"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/backend"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/metrics"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/router"
)

// Options configures a Handler.
type Options struct {
	MaxBodySize    int64
	MaxAttempts    int
	DefaultTimeout time.Duration
	MaxTimeout     time.Duration
	Metrics        *metrics.Metrics      // optional
	Admission      *admission.Controller // optional; nil disables shedding
	// OnResult, if set, observes every completed request (e.g. for canary
	// analysis).
	OnResult func(b *backend.Backend, status int, ttft time.Duration)
}

// Handler forwards OpenAI-compatible requests to a vLLM replica chosen by the
// router and streams the response back to the client chunk by chunk.
//
// Every request runs under a context that is cancelled when either the client
// disconnects or the request deadline passes. That context is attached to the
// upstream request, so the connection to vLLM is torn down immediately and
// vLLM aborts the sequence instead of burning GPU time on tokens nobody will
// read.
type Handler struct {
	router *router.Router
	client *http.Client
	log    *slog.Logger
	opts   Options
}

// New creates a proxy handler.
func New(r *router.Router, client *http.Client, opts Options, log *slog.Logger) *Handler {
	if opts.MaxAttempts < 1 {
		opts.MaxAttempts = 1
	}
	if opts.DefaultTimeout <= 0 {
		opts.DefaultTimeout = 120 * time.Second
	}
	return &Handler{router: r, client: client, log: log, opts: opts}
}

// NewTransport returns an http.Transport tuned for long-lived streaming
// requests to a small number of upstream hosts.
func NewTransport() *http.Transport {
	return &http.Transport{
		Proxy:               nil,
		DialContext:         (&net.Dialer{Timeout: 2 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		MaxIdleConns:        1024,
		MaxIdleConnsPerHost: 256,
		IdleConnTimeout:     90 * time.Second,
		DisableCompression:  true, // never buffer SSE behind gzip
	}
}

// outcome describes how a single upstream attempt ended.
type outcome struct {
	status int  // status recorded for this request
	retry  bool // the request never reached the backend; safe to retry
	ttft   time.Duration
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, h.opts.MaxBodySize))
	if err != nil {
		http.Error(w, "request body too large or unreadable", http.StatusRequestEntityTooLarge)
		return
	}

	timeout := requestTimeout(r, h.opts.DefaultTimeout, h.opts.MaxTimeout)
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()

	if h.opts.Admission != nil {
		waitStart := time.Now()
		release, err := h.opts.Admission.Acquire(ctx)
		if err != nil {
			h.shed(w, r, err)
			return
		}
		defer release()
		h.opts.Metrics.ObserveAdmissionWait(time.Since(waitStart))
	}

	tried := map[*backend.Backend]bool{}
	for attempt := 1; attempt <= h.opts.MaxAttempts; attempt++ {
		b := h.router.Pick(tried)
		if b == nil {
			http.Error(w, "no healthy backends", http.StatusServiceUnavailable)
			return
		}
		tried[b] = true

		res := h.forward(ctx, w, r, b, body, start)
		if !res.retry {
			h.observe(b, res, start)
			return
		}
		h.opts.Metrics.ObserveRetry()
		h.log.Warn("retrying on another backend", "backend", b.Name, "attempt", attempt)
	}
	http.Error(w, "upstream unavailable", http.StatusBadGateway)
}

// shed rejects a request that admission control refused.
func (h *Handler) shed(w http.ResponseWriter, r *http.Request, err error) {
	var reason string
	status := http.StatusTooManyRequests
	switch {
	case errors.Is(err, admission.ErrQueueFull):
		reason = "queue_full"
	case errors.Is(err, admission.ErrQueueTimeout):
		reason = "queue_timeout"
	case errors.Is(err, admission.ErrNoCapacity):
		reason, status = "no_capacity", http.StatusServiceUnavailable
	case r.Context().Err() != nil:
		return // client gave up while queued
	default: // our own deadline expired while queued
		reason, status = "deadline", http.StatusGatewayTimeout
	}
	h.opts.Metrics.ObserveShed(reason)
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Retry-After", "1")
	w.WriteHeader(status)
	fmt.Fprintf(w, `{"error":{"message":"request shed by gateway: %s","type":"overloaded","code":%q}}`+"\n", err, reason)
}

func (h *Handler) observe(b *backend.Backend, res outcome, start time.Time) {
	m := h.opts.Metrics
	m.ObserveRequest(b.Pool, b.Name, res.status, res.ttft, time.Since(start))
	if h.opts.OnResult != nil {
		h.opts.OnResult(b, res.status, res.ttft)
	}
	switch res.status {
	case StatusClientClosed:
		m.ObserveCancel(b.Pool, "client_disconnect")
	case http.StatusGatewayTimeout:
		m.ObserveCancel(b.Pool, "deadline")
	}
}

// forward sends one attempt to b under ctx.
func (h *Handler) forward(ctx context.Context, w http.ResponseWriter, r *http.Request, b *backend.Backend, body []byte, start time.Time) outcome {
	release := b.Acquire()
	defer release()

	target := b.URL.JoinPath(r.URL.Path)
	target.RawQuery = r.URL.RawQuery
	out, err := http.NewRequestWithContext(ctx, r.Method, target.String(), bytes.NewReader(body))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return outcome{status: http.StatusBadRequest}
	}
	copyHeaders(out.Header, r.Header)
	out.ContentLength = int64(len(body))
	if dl, ok := ctx.Deadline(); ok {
		setRemaining(out.Header, dl)
	}

	resp, err := h.client.Do(out)
	if err != nil {
		switch {
		case r.Context().Err() != nil:
			// Client went away; nothing to write.
			return outcome{status: StatusClientClosed}
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			http.Error(w, "request deadline exceeded", http.StatusGatewayTimeout)
			return outcome{status: http.StatusGatewayTimeout}
		case isDialError(err):
			return outcome{retry: true, status: http.StatusBadGateway}
		}
		h.log.Warn("upstream request failed", "backend", b.Name, "err", err)
		http.Error(w, "upstream error", http.StatusBadGateway)
		return outcome{status: http.StatusBadGateway}
	}
	defer resp.Body.Close()

	copyHeaders(w.Header(), resp.Header)
	w.Header().Set("X-Gateway-Backend", b.Name)
	w.WriteHeader(resp.StatusCode)

	res := outcome{status: resp.StatusCode}
	_, err = streamCopy(w, resp.Body, func() { res.ttft = time.Since(start) })
	if err != nil {
		switch {
		case r.Context().Err() != nil:
			res.status = StatusClientClosed
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			// Headers are already sent; the stream is simply truncated.
			res.status = http.StatusGatewayTimeout
		default:
			h.log.Debug("stream copy ended", "backend", b.Name, "err", err)
		}
	}
	return res
}

func isDialError(err error) bool {
	var op *net.OpError
	return errors.As(err, &op) && op.Op == "dial"
}

// streamCopy copies src to w, flushing after every read so that SSE tokens
// reach the client as soon as the upstream produces them. onFirst is invoked
// once, when the first bytes arrive.
func streamCopy(w http.ResponseWriter, src io.Reader, onFirst func()) (int64, error) {
	rc := http.NewResponseController(w)
	buf := make([]byte, 16*1024)
	var n int64
	for {
		nr, rerr := src.Read(buf)
		if nr > 0 {
			if onFirst != nil {
				onFirst()
				onFirst = nil
			}
			nw, werr := w.Write(buf[:nr])
			n += int64(nw)
			if werr != nil {
				return n, werr
			}
			_ = rc.Flush()
		}
		if rerr == io.EOF {
			return n, nil
		}
		if rerr != nil {
			return n, rerr
		}
	}
}

var hopHeaders = []string{
	"Connection", "Proxy-Connection", "Keep-Alive", "Proxy-Authenticate",
	"Proxy-Authorization", "Te", "Trailer", "Transfer-Encoding", "Upgrade",
}

func copyHeaders(dst, src http.Header) {
	for k, vv := range src {
		for _, v := range vv {
			dst.Add(k, v)
		}
	}
	for _, h := range hopHeaders {
		dst.Del(h)
	}
	dst.Del("Content-Length")
}
