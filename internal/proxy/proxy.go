// Package proxy implements the OpenAI-compatible streaming reverse proxy.
package proxy

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// Handler forwards OpenAI-compatible requests to an upstream vLLM server and
// streams the response back to the client chunk by chunk.
type Handler struct {
	upstream    *url.URL
	client      *http.Client
	log         *slog.Logger
	maxBodySize int64
}

// New creates a proxy handler for a single upstream.
func New(upstream *url.URL, maxBody int64, log *slog.Logger) *Handler {
	return &Handler{
		upstream:    upstream,
		client:      &http.Client{Transport: NewTransport()},
		log:         log,
		maxBodySize: maxBody,
	}
}

// NewTransport returns an http.Transport tuned for long-lived streaming
// requests to a small number of upstream hosts.
func NewTransport() *http.Transport {
	return &http.Transport{
		Proxy:               nil,
		MaxIdleConns:        1024,
		MaxIdleConnsPerHost: 256,
		IdleConnTimeout:     90 * time.Second,
		DisableCompression:  true, // never buffer SSE behind gzip
		ForceAttemptHTTP2:   false,
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, h.maxBodySize))
	if err != nil {
		http.Error(w, "request body too large or unreadable", http.StatusRequestEntityTooLarge)
		return
	}

	target := *h.upstream
	target.Path = singleJoin(h.upstream.Path, r.URL.Path)
	target.RawQuery = r.URL.RawQuery

	out, err := http.NewRequestWithContext(r.Context(), r.Method, target.String(), bytes.NewReader(body))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	copyHeaders(out.Header, r.Header)
	out.ContentLength = int64(len(body))

	resp, err := h.client.Do(out)
	if err != nil {
		h.log.Warn("upstream request failed", "err", err)
		http.Error(w, "upstream unavailable", http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	copyHeaders(w.Header(), resp.Header)
	w.WriteHeader(resp.StatusCode)
	if _, err := streamCopy(w, resp.Body, nil); err != nil && !errors.Is(err, context.Canceled) {
		h.log.Debug("stream copy ended", "err", err)
	}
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

func singleJoin(a, b string) string {
	switch {
	case strings.HasSuffix(a, "/") && strings.HasPrefix(b, "/"):
		return a + b[1:]
	case !strings.HasSuffix(a, "/") && !strings.HasPrefix(b, "/") && a != "":
		return a + "/" + b
	}
	return a + b
}
