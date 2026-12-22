// Package config loads which AIdome organizations to read.
//
// Keys are never written in the configuration file: each target names an
// environment variable or a file that holds its key.
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strings"

	"go.yaml.in/yaml/v3"
)

// DefaultTargetName names the target configured without a file.
const DefaultTargetName = "default"

// Config is the set of organizations to read and what to publish.
type Config struct {
	// URL is the AIdome base URL for targets that do not set their own.
	URL     string   `yaml:"aidome_url"`
	Targets []Target `yaml:"targets"`
	Metrics Metrics  `yaml:"metrics"`
}

// Target is one organization key.
type Target struct {
	Name    string `yaml:"name"`
	URL     string `yaml:"aidome_url"`
	KeyEnv  string `yaml:"key_env"`
	KeyFile string `yaml:"key_file"`
}

// Metrics limits what is published.
type Metrics struct {
	// Allow lists the contract metrics to publish. Empty publishes all.
	Allow []string `yaml:"allow"`
}

// Options are the settings given outside the file.
type Options struct {
	File      string
	URL       string
	KeyFile   string
	AllowHTTP bool
	Getenv    func(string) string
}

// Load builds and validates the configuration.
func Load(o Options) (*Config, error) {
	if o.Getenv == nil {
		o.Getenv = os.Getenv
	}
	cfg := &Config{}
	if o.File != "" {
		if err := readFile(o.File, cfg); err != nil {
			return nil, err
		}
		if o.KeyFile != "" {
			return nil, errors.New("set keys in the configuration file, not with --aidome.key-file")
		}
	}
	if cfg.URL == "" {
		cfg.URL = o.URL
	}
	if len(cfg.Targets) == 0 {
		t := Target{Name: DefaultTargetName, KeyFile: o.KeyFile}
		if t.KeyFile == "" {
			t.KeyEnv = "AIDOME_KEY"
		}
		cfg.Targets = []Target{t}
	}

	seen := map[string]bool{}
	for i := range cfg.Targets {
		t := &cfg.Targets[i]
		if t.Name == "" {
			return nil, fmt.Errorf("target %d has no name", i+1)
		}
		if seen[t.Name] {
			return nil, fmt.Errorf("target %q is listed twice", t.Name)
		}
		seen[t.Name] = true
		if t.URL == "" {
			t.URL = cfg.URL
		}
		if err := checkURL(t.URL, o.AllowHTTP); err != nil {
			return nil, fmt.Errorf("target %q: %w", t.Name, err)
		}
		if (t.KeyEnv == "") == (t.KeyFile == "") {
			return nil, fmt.Errorf("target %q: set exactly one of key_env and key_file", t.Name)
		}
		// Fail at start on a missing key rather than on the first poll.
		if _, err := t.Key(o.Getenv); err != nil {
			return nil, fmt.Errorf("target %q: %w", t.Name, err)
		}
	}
	return cfg, nil
}

// Key reads the target's key. A key file is read on every call, so a rotated
// key takes effect without a restart.
func (t Target) Key(getenv func(string) string) (string, error) {
	var key, source string
	if t.KeyFile != "" {
		data, err := os.ReadFile(t.KeyFile)
		if err != nil {
			return "", fmt.Errorf("read key file: %w", err)
		}
		key, source = string(data), "key file "+t.KeyFile
	} else {
		key, source = getenv(t.KeyEnv), "environment variable "+t.KeyEnv
	}
	key = strings.TrimSpace(key)
	if key == "" {
		return "", fmt.Errorf("%s is empty", source)
	}
	if strings.ContainsAny(key, " \t\r\n") {
		return "", fmt.Errorf("%s holds more than one word", source)
	}
	return key, nil
}

func readFile(path string, cfg *Config) error {
	data, err := os.ReadFile(path) //nolint:gosec // the operator names this file
	if err != nil {
		return fmt.Errorf("read configuration: %w", err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(cfg); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("parse configuration %s: %w", path, err)
	}
	return nil
}

// checkURL requires HTTPS, so a key is not sent in clear text by mistake.
func checkURL(raw string, allowHTTP bool) error {
	if raw == "" {
		return errors.New("no AIdome URL")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return errors.New("the AIdome URL is not a valid URL")
	}
	if u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return errors.New("the AIdome URL must not hold credentials, a query or a fragment")
	}
	switch u.Scheme {
	case "https":
		return nil
	case "http":
		ip := net.ParseIP(u.Hostname())
		if allowHTTP || u.Hostname() == "localhost" || (ip != nil && ip.IsLoopback()) {
			return nil
		}
		return errors.New("the AIdome URL uses http; use https, or pass --aidome.allow-http")
	default:
		return errors.New("the AIdome URL must start with https://")
	}
}
