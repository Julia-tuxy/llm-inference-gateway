// Command gateway runs the LLM inference gateway.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Julia-tuxy/llm-inference-gateway/internal/backend"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/config"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/metrics"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/proxy"
	"github.com/Julia-tuxy/llm-inference-gateway/internal/router"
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
		p.SetTargets(ctx, pc.Static)
		rt.Pools = append(rt.Pools, p)
	}

	met := metrics.New(func() []*backend.Pool { return rt.Pools })

	mux := http.NewServeMux()
	mux.Handle("/v1/", proxy.New(rt, client, proxy.Options{
		MaxBodySize:    cfg.MaxBodySize,
		MaxAttempts:    cfg.Routing.MaxAttempts,
		DefaultTimeout: cfg.Timeouts.Default.D(),
		MaxTimeout:     cfg.Timeouts.Max.D(),
		Metrics:        met,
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
