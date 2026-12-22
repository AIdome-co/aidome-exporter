package main

import (
	"context"
	"crypto/tls"
	"encoding/pem"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const key = "aid_pat_not-a-real-key"

type syncBuffer struct {
	mu sync.Mutex
	b  strings.Builder
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func freeAddress(t *testing.T) string {
	t.Helper()
	l, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = l.Close() }()
	return l.Addr().String()
}

func fakeAIdome(t *testing.T) *httptest.Server {
	t.Helper()
	body, err := os.ReadFile("../../internal/testdata/v1.example.json")
	if err != nil {
		t.Fatal(err)
	}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write(body)
	}))
	t.Cleanup(s.Close)
	return s
}

// start runs the exporter until the test ends and returns its log.
func start(t *testing.T, args ...string) *syncBuffer {
	t.Helper()
	log := &syncBuffer{}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan int, 1)
	go func() { done <- run(ctx, args, log) }()
	t.Cleanup(func() {
		cancel()
		if code := <-done; code != 0 {
			t.Errorf("exit code %d: %s", code, log)
		}
	})
	return log
}

func get(t *testing.T, client *http.Client, req *http.Request) (int, string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		resp, err := client.Do(req)
		if err == nil {
			body, _ := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			return resp.StatusCode, string(body)
		}
		if time.Now().After(deadline) {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func request(t *testing.T, url string) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, url, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}
	return req
}

func waitFor(t *testing.T, url, want string) string {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		_, body := get(t, http.DefaultClient, request(t, url))
		if strings.Contains(body, want) {
			return body
		}
		if time.Now().After(deadline) {
			t.Fatalf("%q never appeared in:\n%s", want, body)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestServe(t *testing.T) {
	aidome := fakeAIdome(t)
	t.Setenv("AIDOME_KEY", key)
	addr := freeAddress(t)
	log := start(t, "--aidome.url="+aidome.URL, "--web.listen-address="+addr)

	body := waitFor(t, "http://"+addr+"/metrics", `aidome_exporter_up{target="default"} 1`)
	if !strings.Contains(body, `aidome_llm_cost_usd_total{model="gpt-4o",organization="default",provider="openai"} 3.218451`) {
		t.Errorf("metrics:\n%s", body)
	}
	for _, path := range []string{"/-/healthy", "/-/ready"} {
		if status, _ := get(t, http.DefaultClient, request(t, "http://"+addr+path)); status != http.StatusOK {
			t.Errorf("%s = %d", path, status)
		}
	}
	if code := run(context.Background(), []string{"healthcheck", "--web.listen-address=" + addr}, io.Discard); code != 0 {
		t.Error("healthcheck failed")
	}
	if status, page := get(t, http.DefaultClient, request(t, "http://"+addr+"/")); status != http.StatusOK ||
		!strings.Contains(page, "/metrics") {
		t.Errorf("landing page = %d", status)
	}
	_, again := get(t, http.DefaultClient, request(t, "http://"+addr+"/metrics"))
	for _, name := range []string{"promhttp_metric_handler_requests_total", "promhttp_metric_handler_errors_total", "aidome_exporter_polls_total"} {
		if !strings.Contains(again, name) {
			t.Errorf("%s is missing", name)
		}
	}
	if strings.Contains(body, key) || strings.Contains(log.String(), key) {
		t.Error("the key appears in metrics or logs")
	}
}

func TestServeWithWrongKey(t *testing.T) {
	aidome := fakeAIdome(t)
	t.Setenv("AIDOME_KEY", "aid_pat_wrong-but-secret")
	addr := freeAddress(t)
	log := start(t, "--aidome.url="+aidome.URL, "--web.listen-address="+addr)

	body := waitFor(t, "http://"+addr+"/metrics", `aidome_exporter_scrape_errors_total{reason="auth",target="default"} 1`)
	if !strings.Contains(body, `aidome_exporter_up{target="default"} 0`) || strings.Contains(body, "aidome_llm_") {
		t.Errorf("metrics:\n%s", body)
	}
	if status, _ := get(t, http.DefaultClient, request(t, "http://"+addr+"/-/ready")); status != http.StatusOK {
		t.Errorf("ready = %d", status)
	}
	if strings.Contains(log.String(), "wrong-but-secret") || !strings.Contains(log.String(), "refused the key") {
		t.Errorf("log:\n%s", log)
	}
}

func TestServeWithTLSAndPassword(t *testing.T) {
	aidome := fakeAIdome(t)
	t.Setenv("AIDOME_KEY", key)

	// Borrow the test server's certificate for the exporter.
	donor := httptest.NewTLSServer(http.NotFoundHandler())
	t.Cleanup(donor.Close)
	cert := donor.TLS.Certificates[0]
	dir := t.TempDir()
	writeFile := func(name string, data []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	writeFile("cert.pem", pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]}))
	writeFile("key.pem", privateKeyPEM(t, cert))
	hash, err := bcrypt.GenerateFromPassword([]byte("scrape-password"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	webConfig := writeFile("web.yml", []byte("tls_server_config:\n  cert_file: cert.pem\n  key_file: key.pem\n"+
		"basic_auth_users:\n  prom: '"+string(hash)+"'\n"))

	addr, health := freeAddress(t), freeAddress(t)
	start(t, "--aidome.url="+aidome.URL, "--web.listen-address="+addr, "--web.config.file="+webConfig,
		"--health.listen-address="+health)
	client := donor.Client()
	client.Transport.(*http.Transport).TLSClientConfig.MinVersion = tls.VersionTLS12

	if status, _ := get(t, client, request(t, "https://"+addr+"/metrics")); status != http.StatusUnauthorized {
		t.Errorf("without a password = %d", status)
	}
	req := request(t, "https://"+addr+"/metrics")
	req.SetBasicAuth("prom", "scrape-password")
	if status, body := get(t, client, req); status != http.StatusOK || !strings.Contains(body, "aidome_exporter_up") {
		t.Errorf("with a password = %d", status)
	}
	if code := run(context.Background(), []string{"healthcheck", "--web.listen-address=" + addr}, io.Discard); code != 0 {
		t.Error("healthcheck failed against TLS")
	}
	// A refusal is not readiness; the health listener answers for it.
	if code := run(context.Background(), []string{"healthcheck", "--url=http://" + addr + "/-/ready"}, io.Discard); code == 0 {
		t.Error("a refused readiness check passed")
	}
	waitFor(t, "http://"+health+"/-/ready", "ok")
	if code := run(context.Background(), []string{"healthcheck", "--url=http://" + health + "/-/ready"}, io.Discard); code != 0 {
		t.Error("readiness failed on the health listener")
	}
	if status, _ := get(t, http.DefaultClient, request(t, "http://"+health+"/metrics")); status != http.StatusNotFound {
		t.Errorf("/metrics on the health listener = %d", status)
	}
}

func TestCheckConfig(t *testing.T) {
	t.Setenv("AIDOME_KEY", key)
	out := &syncBuffer{}
	if code := run(context.Background(), []string{"check-config", "--aidome.url=https://x.example.com"}, out); code != 0 {
		t.Errorf("exit %d: %s", code, out)
	}
	for name, args := range map[string][]string{
		"no url":     {"check-config"},
		"missing ca": {"check-config", "--aidome.url=https://x.example.com", "--aidome.ca-file=/nonexistent"},
	} {
		t.Setenv("AIDOME_URL", "")
		if code := run(context.Background(), args, io.Discard); code == 0 {
			t.Errorf("%s: exit 0", name)
		}
	}
}

func TestHelpAndVersionExitWithoutStarting(t *testing.T) {
	t.Setenv("AIDOME_KEY", key)
	t.Setenv("AIDOME_URL", "https://x.example.com")
	for flag, want := range map[string]string{"--help": "healthcheck", "--version": version} {
		out := &syncBuffer{}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		code := run(ctx, []string{flag, "--web.listen-address=127.0.0.1:0"}, out)
		cancel()
		if code != 0 || !strings.Contains(out.String(), want) || strings.Contains(out.String(), "Started") {
			t.Errorf("%s: exit %d, output:\n%s", flag, code, out)
		}
	}
}

func TestStartErrors(t *testing.T) {
	t.Setenv("AIDOME_KEY", key)
	t.Setenv("AIDOME_URL", "")
	for name, args := range map[string][]string{
		"no url":          {},
		"short staleness": {"--aidome.url=https://x.example.com", "--poll.staleness-limit=30s"},
		"short interval":  {"--aidome.url=https://x.example.com", "--poll.interval=1ms"},
		"unknown flag":    {"--nope"},
		"nothing to ping": {"healthcheck", "--web.listen-address=127.0.0.1:1"},
	} {
		if code := run(context.Background(), args, io.Discard); code == 0 {
			t.Errorf("%s: exit 0", name)
		}
	}
}
