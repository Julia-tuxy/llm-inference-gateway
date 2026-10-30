// Command gateway runs the LLM inference gateway.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/Julia-tuxy/llm-inference-gateway/internal/admission"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/backend"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/config"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/metrics"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/proxy"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/router"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/warmup"
)

func main() {
	cfgPath := flag.String("config", "configs/gateway.yaml", "path to config file")
	flag.Parse()

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		log.Error("load config", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	client := &http.Client{Transport: proxy.NewTransport()}
	probeClient := &http.Client{Transport: proxy.NewTransport()}

	bal, err := router.NewBalancer(cfg.Routing.Policy, router.LeastLoadOptions{
		QueueWeight: cfg.Routing.QueueWeight,
		Staleness:   cfg.Routing.MetricsStaleness.D(),
	})
	if err != nil {
		log.Error("routing", "err", err)
		os.Exit(1)
	}
	rt := &router.Router{Balancer: bal}
	met := metrics.New(func() []*backend.Pool { return rt.Pools })

	var warmFn func(context.Context, *backend.Backend) error
	if cfg.Warmup.Enabled {
		wc := warmup.Config{
			Model:        cfg.Warmup.Model,
			PromptTokens: cfg.Warmup.PromptTokens,
			MaxTokens:    cfg.Warmup.MaxTokens,
			Timeout:      cfg.Warmup.Timeout.D(),
		}
		warmFn = func(ctx context.Context, b *backend.Backend) error {
			return warmup.Run(ctx, client, b.URL, wc)
		}
	}

	// Admission limit tracks serving capacity: per-backend slots times the
	// number of routable replicas.
	var adm *admission.Controller
	if cfg.Admission.Enabled {
		adm = admission.New(0, cfg.Admission.MaxQueue, cfg.Admission.MaxQueueWait.D())
	}
	onChange := func() {
		n := rt.RoutableCount()
		if adm != nil {
			adm.SetLimit(n * cfg.Admission.MaxInflightPerBackend)
		}
		log.Info("routable backends changed", "count", n)
	}
	for _, pc := range cfg.Pools {
		p := backend.NewPool(pc.Name, backend.HealthConfig{
			Path:               cfg.Health.Path,
			Interval:           cfg.Health.Interval.D(),
			Timeout:            cfg.Health.Timeout.D(),
			HealthyThreshold:   cfg.Health.HealthyThreshold,
			UnhealthyThreshold: cfg.Health.UnhealthyThreshold,
			MetricsPath:        cfg.Health.MetricsPath,
			ScrapeInterval:     cfg.Health.ScrapeInterval.D(),
		}, probeClient, log)
		p.OnChange = onChange
		p.Warmup = warmFn
		p.OnWarmup = func(b *backend.Backend, d time.Duration, err error) { met.ObserveWarmup(b.Pool, d, err) }
		rt.Pools = append(rt.Pools, p)
	}
	for i, pc := range cfg.Pools {
		d := &backend.Discoverer{
			Pool:     rt.Pools[i],
			Static:   pc.Static,
			Interval: pc.DNSRefresh.D(),
			Log:      log,
		}
		if pc.DNS != "" {
			host, port, _ := net.SplitHostPort(pc.DNS)
			d.DNSHost = host
			d.DNSPort, _ = strconv.Atoi(port)
		}
		go d.Run(ctx)
	}

	if adm != nil {
		met.RegisterAdmission(func() (int, int, int) {
			s := adm.Stats()
			return s.Limit, s.Inflight, s.Queued
		})
	}

	mux := http.NewServeMux()
	mux.Handle("/v1/", proxy.New(rt, client, proxy.Options{
		MaxBodySize:    cfg.MaxBodySize,
		MaxAttempts:    cfg.Routing.MaxAttempts,
		DefaultTimeout: cfg.Timeouts.Default.D(),
		MaxTimeout:     cfg.Timeouts.Max.D(),
		Metrics:        met,
		Admission:      adm,
	}, log))
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		if rt.RoutableCount() == 0 {
			http.Error(w, "no routable backends", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	srv := &http.Server{Addr: cfg.Listen, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		log.Info("gateway listening", "addr", cfg.Listen, "policy", bal.Name())
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("server", "err", err)
			os.Exit(1)
		}
	}()
	admin := http.NewServeMux()
	admin.Handle("/metrics", met.Handler())
	adminSrv := &http.Server{Addr: cfg.AdminListen, Handler: admin, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		log.Info("admin listening", "addr", cfg.AdminListen)
		if err := adminSrv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Error("admin server", "err", err)
		}
	}()

	<-ctx.Done()
	_ = adminSrv.Close()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
