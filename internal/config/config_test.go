package config

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"gopkg.in/yaml.v3"
)

func TestLoadRepoConfig(t *testing.T) {
	cfg, err := Load("../../configs/gateway.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Routing.Policy != "least-load" || len(cfg.Pools) == 0 || cfg.Health.ScrapeInterval.D() != 250*time.Millisecond {
		t.Fatalf("unexpected config: %+v", cfg)
	}
}

// TestKubernetesConfigMaps validates every gateway.yaml embedded in a
// ConfigMap under deploy/, so manifests cannot drift from the code.
func TestKubernetesConfigMaps(t *testing.T) {
	files, _ := filepath.Glob("../../deploy/k8s/*/*.yaml")
	found := 0
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		dec := yaml.NewDecoder(bytes.NewReader(b))
		for {
			var doc struct {
				Kind string            `yaml:"kind"`
				Data map[string]string `yaml:"data"`
			}
			if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			raw, ok := doc.Data["gateway.yaml"]
			if doc.Kind != "ConfigMap" || !ok {
				continue
			}
			found++
			cfg := Default()
			if err := yaml.Unmarshal([]byte(raw), &cfg); err != nil {
				t.Fatalf("%s: %v", f, err)
			}
			if err := cfg.Validate(); err != nil {
				t.Fatalf("%s: %v", f, err)
			}
		}
	}
	if found == 0 {
		t.Fatal("no gateway ConfigMaps found")
	}
}

func TestValidateRejects(t *testing.T) {
	bad := []string{
		"pools: []",
		"pools: [{name: a}]",
		"pools: [{name: a, static: [x]}, {name: a, static: [y]}]",
		"pools: [{name: a, dns: nohostport}]",
		"pools: [{name: a, static: [x]}]\nrouting: {max_attempts: 0}",
		"pools: [{name: a, static: [x]}]\nhealth: {interval: banana}",
	}
	for _, in := range bad {
		cfg := Default()
		err := yaml.Unmarshal([]byte(in), &cfg)
		if err == nil {
			err = cfg.Validate()
		}
		if err == nil {
			t.Errorf("expected error for %q", in)
		}
	}
}
