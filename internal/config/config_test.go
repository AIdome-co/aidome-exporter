package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func env(values map[string]string) func(string) string {
	return func(k string) string { return values[k] }
}

func write(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoadSingleTargetFromEnvironment(t *testing.T) {
	cfg, err := Load(Options{URL: "https://aidome.example.com", Getenv: env(map[string]string{"AIDOME_KEY": "k"})})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Targets) != 1 || cfg.Targets[0].Name != DefaultTargetName || cfg.Targets[0].KeyEnv != "AIDOME_KEY" {
		t.Fatalf("targets = %+v", cfg.Targets)
	}
}

func TestLoadFile(t *testing.T) {
	keyFile := write(t, "file-key\n")
	cfgFile := write(t, `
aidome_url: https://aidome.example.com
targets:
  - name: a
    key_env: KEY_A
  - name: b
    aidome_url: https://other.example.com
    key_file: `+keyFile+`
metrics:
  allow: [aidome_llm_cost_usd_total]
`)
	getenv := env(map[string]string{"KEY_A": "a-key"})
	cfg, err := Load(Options{File: cfgFile, Getenv: getenv})
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Targets[0].URL != "https://aidome.example.com" || cfg.Targets[1].URL != "https://other.example.com" {
		t.Errorf("urls = %q, %q", cfg.Targets[0].URL, cfg.Targets[1].URL)
	}
	if key, err := cfg.Targets[1].Key(getenv); err != nil || key != "file-key" {
		t.Errorf("key = %q, %v", key, err)
	}
	if len(cfg.Metrics.Allow) != 1 {
		t.Errorf("allow = %v", cfg.Metrics.Allow)
	}
}

func TestLoadRejects(t *testing.T) {
	ok := env(map[string]string{"AIDOME_KEY": "k", "K": "k", "TWO": "a b"})
	const url = "https://aidome.example.com"
	tests := map[string]struct {
		opts Options
		file string
		want string
	}{
		"no url":         {opts: Options{}, want: "no AIdome URL"},
		"plain http":     {opts: Options{URL: "http://aidome.example.com"}, want: "uses http"},
		"other scheme":   {opts: Options{URL: "ftp://aidome.example.com"}, want: "https://"},
		"userinfo":       {opts: Options{URL: "https://u:p@aidome.example.com"}, want: "credentials"},
		"no key":         {opts: Options{URL: url, Getenv: env(nil)}, want: "is empty"},
		"missing file":   {opts: Options{URL: url, KeyFile: "/does/not/exist"}, want: "read key file"},
		"inline key":     {file: "aidome_url: " + url + "\ntargets:\n  - name: a\n    key: secret\n", want: "field key not found"},
		"no name":        {file: "targets:\n  - key_env: K\n", opts: Options{URL: url}, want: "no name"},
		"duplicate":      {file: "targets:\n  - {name: a, key_env: K}\n  - {name: a, key_env: K}\n", opts: Options{URL: url}, want: "twice"},
		"two sources":    {file: "targets:\n  - {name: a, key_env: K, key_file: f}\n", opts: Options{URL: url}, want: "exactly one"},
		"two words":      {file: "targets:\n  - {name: a, key_env: TWO}\n", opts: Options{URL: url}, want: "more than one word"},
		"file plus flag": {file: "aidome_url: " + url + "\n", opts: Options{KeyFile: "f"}, want: "not with --aidome.key-file"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			if tc.opts.Getenv == nil {
				tc.opts.Getenv = ok
			}
			if tc.file != "" {
				tc.opts.File = write(t, tc.file)
			}
			_, err := Load(tc.opts)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want it to contain %q", err, tc.want)
			}
			if strings.Contains(err.Error(), "secret") || strings.Contains(err.Error(), "a b") {
				t.Errorf("error shows key material: %v", err)
			}
		})
	}
}

func TestAllowedHTTP(t *testing.T) {
	getenv := env(map[string]string{"AIDOME_KEY": "k"})
	for _, o := range []Options{
		{URL: "http://localhost:8000"},
		{URL: "http://127.0.0.1:8000"},
		{URL: "http://aidome.internal", AllowHTTP: true},
	} {
		o.Getenv = getenv
		if _, err := Load(o); err != nil {
			t.Errorf("%s: %v", o.URL, err)
		}
	}
}

// The published example must keep loading.
func TestExampleFile(t *testing.T) {
	cfg, err := Load(Options{
		File:   "../../examples/config.yaml",
		Getenv: env(map[string]string{"AIDOME_KEY_SALES": "a", "AIDOME_KEY_SUPPORT": "b"}),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Targets) != 2 {
		t.Errorf("targets = %d", len(cfg.Targets))
	}
}
