// Package proxy implements the OpenAI-compatible streaming reverse proxy.
package proxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/Julia-tuxy/llm-inference-gateway/internal/backend"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/router"
)

// Options configures a Handler.
type Options struct {
	MaxBodySize int64
	MaxAttempts int
}

// Handler forwards OpenAI-compatible requests to a vLLM replica chosen by the
// router and streams the response back to the client chunk by chunk.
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

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, h.opts.MaxBodySize))
	if err != nil {
		http.Error(w, "request body too large or unreadable", http.StatusRequestEntityTooLarge)
		return
	}

	tried := map[*backend.Backend]bool{}
	for attempt := 1; attempt <= h.opts.MaxAttempts; attempt++ {
		b := h.router.Pick(tried)
		if b == nil {
			http.Error(w, "no healthy backends", http.StatusServiceUnavailable)
			return
		}
		tried[b] = true

		retry := h.forward(w, r, b, body)
		if !retry {
			return
		}
		h.log.Warn("retrying on another backend", "backend", b.Name, "attempt", attempt)
	}
	http.Error(w, "upstream unavailable", http.StatusBadGateway)
}

// forward sends one attempt to b. It returns true only when the request
// never reached the backend and may safely be retried elsewhere.
func (h *Handler) forward(w http.ResponseWriter, r *http.Request, b *backend.Backend, body []byte) (retry bool) {
	release := b.Acquire()
	defer release()

	target := b.URL.JoinPath(r.URL.Path)
	target.RawQuery = r.URL.RawQuery
	out, err := http.NewRequestWithContext(r.Context(), r.Method, target.String(), bytes.NewReader(body))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return false
	}
	copyHeaders(out.Header, r.Header)
	out.ContentLength = int64(len(body))

	resp, err := h.client.Do(out)
	if err != nil {
		if isDialError(err) {
			return true
		}
		h.log.Warn("upstream request failed", "backend", b.Name, "err", err)
		http.Error(w, "upstream error", http.StatusBadGateway)
		return false
	}
	defer resp.Body.Close()

	copyHeaders(w.Header(), resp.Header)
	w.Header().Set("X-Gateway-Backend", b.Name)
	w.WriteHeader(resp.StatusCode)
	if _, err := streamCopy(w, resp.Body, nil); err != nil && !errors.Is(err, context.Canceled) {
		h.log.Debug("stream copy ended", "backend", b.Name, "err", err)
	}
	return false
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
