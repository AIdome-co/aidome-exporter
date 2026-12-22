package client

import (
	"context"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const secret = "aid_pat_not-a-real-key"

func example(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile("../testdata/v1.example.json")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func newClient(t *testing.T, url, caFile string) *Client {
	t.Helper()
	httpClient, err := NewHTTPClient(caFile, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	c, err := New(url, func() (string, error) { return secret, nil }, httpClient, "test-agent")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func server(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(h)
	t.Cleanup(s.Close)
	return s
}

func TestFetchThenNotModified(t *testing.T) {
	body := example(t)
	s := server(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/sub/api/v1/telemetry/metrics" {
			t.Errorf("path = %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer "+secret || r.Header.Get("User-Agent") != "test-agent" {
			t.Errorf("headers = %v", r.Header)
		}
		w.Header().Set("ETag", `"v1"`)
		if r.Header.Get("If-None-Match") == `"v1"` {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		_, _ = w.Write(body)
	})
	c := newClient(t, s.URL+"/sub/", "")

	first, err := c.Fetch(context.Background(), "")
	if err != nil || first.Document == nil || first.ETag != `"v1"` {
		t.Fatalf("first = %+v, %v", first, err)
	}
	second, err := c.Fetch(context.Background(), first.ETag)
	if err != nil || second.Document != nil || second.ETag != `"v1"` {
		t.Fatalf("second = %+v, %v", second, err)
	}
}

func TestFetchStatusErrors(t *testing.T) {
	tests := map[string]struct {
		status     int
		body       string
		retryAfter string
		wantCode   string
		wantRetry  time.Duration
	}{
		"bad key":      {status: 401, body: `{"error":"invalid_token"}`, wantCode: "invalid_token"},
		"rate limited": {status: 429, body: `{"detail":"slow down"}`, retryAfter: "30", wantRetry: 30 * time.Second},
		"free text":    {status: 500, body: `{"error":"Traceback: ` + secret + `"}`},
		"not json":     {status: 502, body: "<html>bad gateway</html>"},
	}
	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			s := server(t, func(w http.ResponseWriter, _ *http.Request) {
				if tc.retryAfter != "" {
					w.Header().Set("Retry-After", tc.retryAfter)
				}
				w.WriteHeader(tc.status)
				_, _ = w.Write([]byte(tc.body))
			})
			_, err := newClient(t, s.URL, "").Fetch(context.Background(), "")
			var se *StatusError
			if !errors.As(err, &se) {
				t.Fatalf("err = %v", err)
			}
			if se.Status != tc.status || se.Code != tc.wantCode || se.RetryAfter != tc.wantRetry {
				t.Errorf("got %+v", se)
			}
			if strings.Contains(err.Error(), secret) || strings.Contains(err.Error(), "html") {
				t.Errorf("error leaks: %v", err)
			}
		})
	}
}

// doc is a v1 document with the given metrics field.
func doc(metrics string) string {
	return `{"schema_version":1,"organization_id":"a","generated_at":"2026-01-01T00:00:00Z","key":{"id":"k"},` + metrics + `}`
}

func TestFetchAcceptsEmptyMetrics(t *testing.T) {
	s := server(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(doc(`"metrics":[]`))) })
	if _, err := newClient(t, s.URL, "").Fetch(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
}

func TestFetchRejectsUnusableDocuments(t *testing.T) {
	for name, body := range map[string]string{
		"not json":       "hello",
		"future version": `{"schema_version":2,"organization_id":"a"}`,
		"no org":         `{"schema_version":1}`,
		"only the org":   `{"schema_version":1,"organization_id":"a"}`,
		"no metrics":     doc(`"metrics":null`),
		"no series":      doc(`"metrics":[{"name":"aidome_x","type":"counter","label_names":[]}]`),
		"no value":       doc(`"metrics":[{"name":"aidome_x","type":"counter","label_names":[],"series":[{"labels":{}}]}]`),
	} {
		t.Run(name, func(t *testing.T) {
			s := server(t, func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(body)) })
			_, err := newClient(t, s.URL, "").Fetch(context.Background(), "")
			if !errors.Is(err, ErrInvalidResponse) {
				t.Fatalf("err = %v", err)
			}
		})
	}
}

func TestFetchDoesNotFollowRedirects(t *testing.T) {
	other := server(t, func(http.ResponseWriter, *http.Request) {
		t.Error("the redirect target was called")
	})
	s := server(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL, http.StatusFound)
	})
	_, err := newClient(t, s.URL, "").Fetch(context.Background(), "")
	var se *StatusError
	if !errors.As(err, &se) || se.Status != http.StatusFound {
		t.Fatalf("err = %v", err)
	}
}

func TestPrivateCertificateAuthority(t *testing.T) {
	body := example(t)
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
	t.Cleanup(s.Close)

	if _, err := newClient(t, s.URL, "").Fetch(context.Background(), ""); err == nil {
		t.Fatal("an unknown certificate was accepted")
	}

	caFile := filepath.Join(t.TempDir(), "ca.pem")
	block := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: s.Certificate().Raw})
	if err := os.WriteFile(caFile, block, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := newClient(t, s.URL, caFile).Fetch(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
}

func TestBadCAFile(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "ca.pem")
	if err := os.WriteFile(bad, []byte("nothing"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{bad, bad + ".missing"} {
		if _, err := NewHTTPClient(path, time.Second); err == nil {
			t.Errorf("%s: no error", path)
		}
	}
}
