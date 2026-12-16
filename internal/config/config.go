// Package config loads and validates the gateway configuration.
package config

import (
	"fmt"
	"net"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Duration is a time.Duration that unmarshals from strings like "250ms" or "2s".
type Duration time.Duration

// D returns the value as a time.Duration.
func (d Duration) D() time.Duration { return time.Duration(d) }

// UnmarshalYAML implements yaml.Unmarshaler.
func (d *Duration) UnmarshalYAML(n *yaml.Node) error {
	var s string
	if err := n.Decode(&s); err != nil {
		return err
	}
	v, err := time.ParseDuration(s)
	if err != nil {
		return fmt.Errorf("invalid duration %q: %w", s, err)
	}
	*d = Duration(v)
	return nil
}

// MarshalYAML implements yaml.Marshaler.
func (d Duration) MarshalYAML() (any, error) { return time.Duration(d).String(), nil }

// Config is the top-level gateway configuration.
type Config struct {
	Listen      string    `yaml:"listen"`
	AdminListen string    `yaml:"admin_listen"`
	Pools       []Pool    `yaml:"pools"`
	Health      Health    `yaml:"health"`
	Routing     Routing   `yaml:"routing"`
	Admission   Admission `yaml:"admission"`
	Warmup      Warmup    `yaml:"warmup"`
	Canary      Canary    `yaml:"canary"`
	Timeouts    Timeouts  `yaml:"timeouts"`
	MaxBodySize int64     `yaml:"max_body_bytes"`
}

// Pool is a named group of vLLM replicas.
type Pool struct {
	Name   string   `yaml:"name"`
	Static []string `yaml:"static"`
	// DNS is "host:port" of a (headless) Service whose A records are the
	// replicas, e.g. "vllm-stable.llm.svc.cluster.local:8000".
	DNS        string   `yaml:"dns"`
	DNSRefresh Duration `yaml:"dns_refresh"`
}

// Health configures active health checking of replicas.
type Health struct {
	Path               string   `yaml:"path"`
	Interval           Duration `yaml:"interval"`
	Timeout            Duration `yaml:"timeout"`
	HealthyThreshold   int      `yaml:"healthy_threshold"`
	UnhealthyThreshold int      `yaml:"unhealthy_threshold"`
	// MetricsPath is vLLM's Prometheus endpoint, scraped for queue depth.
	MetricsPath    string   `yaml:"metrics_path"`
	ScrapeInterval Duration `yaml:"scrape_interval"`
}

// Routing configures backend selection.
type Routing struct {
	// Policy is "round-robin" or "least-load".
	Policy string `yaml:"policy"`
	// MaxAttempts bounds retries on connection failures (before any byte is
	// sent to the client).
	MaxAttempts int `yaml:"max_attempts"`
	// QueueWeight is how many in-flight requests one queued vLLM request is
	// worth in the least-load score.
	QueueWeight float64 `yaml:"queue_weight"`
	// MetricsStaleness is the age after which scraped vLLM stats are ignored.
	MetricsStaleness Duration `yaml:"metrics_staleness"`
}

// Admission configures load shedding.
type Admission struct {
	Enabled bool `yaml:"enabled"`
	// MaxInflightPerBackend times the number of routable backends is the
	// gateway-wide concurrency limit. Set it near vLLM's max_num_seqs so
	// admitted work starts on the GPU promptly instead of queueing in vLLM.
	MaxInflightPerBackend int `yaml:"max_inflight_per_backend"`
	// MaxQueue bounds how many requests may wait for a slot.
	MaxQueue int `yaml:"max_queue"`
	// MaxQueueWait is how long a request may wait before being shed.
	MaxQueueWait Duration `yaml:"max_queue_wait"`
}

// Warmup configures inference warm-up gating of new or recovered replicas.
type Warmup struct {
	Enabled bool `yaml:"enabled"`
	// Model to request; empty means discover from /v1/models.
	Model        string   `yaml:"model"`
	PromptTokens []int    `yaml:"prompt_tokens"`
	MaxTokens    int      `yaml:"max_tokens"`
	Timeout      Duration `yaml:"timeout"`
}

// Canary configures progressive rollout between pools "stable" and "canary".
type Canary struct {
	Enabled      bool     `yaml:"enabled"`
	AutoStart    bool     `yaml:"auto_start"`
	Steps        []int    `yaml:"steps"`
	StepInterval Duration `yaml:"step_interval"`
	MinRequests  int      `yaml:"min_requests"`
	SLO          struct {
		TTFTp99      Duration `yaml:"ttft_p99"`
		MaxErrorRate float64  `yaml:"max_error_rate"`
		TPOTp99      Duration `yaml:"tpot_p99"` // 0 = disabled
	} `yaml:"slo"`
}

// Timeouts bounds how long a request may run end to end.
type Timeouts struct {
	// Default is applied when the client does not send a deadline.
	Default Duration `yaml:"default"`
	// Max caps any client-supplied deadline.
	Max Duration `yaml:"max"`
}

// Default returns a configuration with sensible defaults.
func Default() Config {
	return Config{
		Listen:      ":8080",
		AdminListen: ":9090",
		Timeouts: Timeouts{
			Default: Duration(120 * time.Second),
			Max:     Duration(600 * time.Second),
		},
		MaxBodySize: 8 << 20,
		Health: Health{
			Path:               "/health",
			Interval:           Duration(2 * time.Second),
			Timeout:            Duration(time.Second),
			HealthyThreshold:   1,
			UnhealthyThreshold: 3,
			MetricsPath:        "/metrics",
			ScrapeInterval:     Duration(250 * time.Millisecond),
		},
		Admission: Admission{
			Enabled:               true,
			MaxInflightPerBackend: 16,
			MaxQueue:              64,
			MaxQueueWait:          Duration(time.Second),
		},
		Warmup: Warmup{
			Enabled:      true,
			PromptTokens: []int{16, 512, 2048},
			MaxTokens:    8,
			Timeout:      Duration(120 * time.Second),
		},
		Canary: func() Canary {
			c := Canary{
				AutoStart:    true,
				Steps:        []int{5, 25, 50},
				StepInterval: Duration(time.Minute),
				MinRequests:  50,
			}
			c.SLO.TTFTp99 = Duration(2 * time.Second)
			c.SLO.MaxErrorRate = 0.01
			return c
		}(),
		Routing: Routing{
			Policy:           "least-load",
			MaxAttempts:      2,
			QueueWeight:      1.0,
			MetricsStaleness: Duration(2 * time.Second),
		},
	}
}

// Load reads a YAML file on top of the defaults.
func Load(path string) (Config, error) {
	cfg := Default()
	if path == "" {
		return cfg, cfg.Validate()
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return cfg, err
	}
	if err := yaml.Unmarshal(b, &cfg); err != nil {
		return cfg, fmt.Errorf("parse %s: %w", path, err)
	}
	return cfg, cfg.Validate()
}

// Validate checks the configuration for obvious mistakes.
func (c Config) Validate() error {
	if len(c.Pools) == 0 {
		return fmt.Errorf("at least one pool must be configured")
	}
	seen := map[string]bool{}
	for _, p := range c.Pools {
		if p.Name == "" || seen[p.Name] {
			return fmt.Errorf("pool names must be unique and non-empty")
		}
		seen[p.Name] = true
		if len(p.Static) == 0 && p.DNS == "" {
			return fmt.Errorf("pool %q: set static targets and/or dns", p.Name)
		}
		if p.DNS != "" {
			if _, _, err := net.SplitHostPort(p.DNS); err != nil {
				return fmt.Errorf("pool %q: dns must be host:port: %w", p.Name, err)
			}
		}
	}
	if c.Routing.MaxAttempts < 1 {
		return fmt.Errorf("routing.max_attempts must be >= 1")
	}
	if c.Admission.Enabled && (c.Admission.MaxInflightPerBackend < 1 || c.Admission.MaxQueue < 0 || c.Admission.MaxQueueWait < 0) {
		return fmt.Errorf("admission: need max_inflight_per_backend >= 1 and non-negative queue settings")
	}
	if c.Canary.Enabled {
		if !seen["stable"] || !seen["canary"] {
			return fmt.Errorf("canary: pools named \"stable\" and \"canary\" are required")
		}
		prev := 0
		for _, w := range c.Canary.Steps {
			if w <= prev || w > 100 {
				return fmt.Errorf("canary: steps must be ascending percentages in (0, 100]")
			}
			prev = w
		}
	}
	if c.Timeouts.Default <= 0 || c.Timeouts.Max < c.Timeouts.Default {
		return fmt.Errorf("timeouts: need 0 < default <= max")
	}
	return nil
}
