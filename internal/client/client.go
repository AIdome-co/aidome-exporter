// Package client reads the AIdome Telemetry API.
//
// Errors never carry the key or the response body.
package client

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"time"

	"github.com/AIdome-co/aidome-exporter/internal/contract"
)

// maxBody bounds a response. The contract caps series per metric, so a real
// document is far smaller.
const maxBody = 32 << 20

var errorCode = regexp.MustCompile(`^[a-z_]{1,64}$`)

// ErrInvalidResponse marks a response that is not a usable v1 document.
var ErrInvalidResponse = errors.New("invalid response")

// KeyError means the key could not be read, so AIdome was not called.
type KeyError struct{ Err error }

func (e *KeyError) Error() string { return e.Err.Error() }

// Unwrap returns the cause.
func (e *KeyError) Unwrap() error { return e.Err }

// StatusError is a response other than 200 or 304.
type StatusError struct {
	Status     int
	Code       string
	RetryAfter time.Duration
}

func (e *StatusError) Error() string {
	msg := fmt.Sprintf("AIdome answered %d %s", e.Status, http.StatusText(e.Status))
	if e.Code != "" {
		msg += " (" + e.Code + ")"
	}
	return msg
}

// Result is one successful read. Document is nil when AIdome answered that
// nothing changed since the given ETag.
type Result struct {
	Document *contract.Document
	ETag     string
}

// Client reads one organization's totals.
type Client struct {
	endpoint  string
	key       func() (string, error)
	userAgent string
	http      *http.Client
}

// NewHTTPClient returns a client that honors the proxy environment variables,
// trusts the extra certificate authority in caFile, and never follows a
// redirect, so a key is not handed to another host.
func NewHTTPClient(caFile string, timeout time.Duration) (*http.Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{MinVersion: tls.VersionTLS12}
	if caFile != "" {
		pem, err := os.ReadFile(caFile) //nolint:gosec // the operator names this file
		if err != nil {
			return nil, fmt.Errorf("read CA file: %w", err)
		}
		pool, err := x509.SystemCertPool()
		if err != nil {
			pool = x509.NewCertPool()
		}
		if !pool.AppendCertsFromPEM(pem) {
			return nil, fmt.Errorf("no certificate found in CA file %s", caFile)
		}
		transport.TLSClientConfig.RootCAs = pool
	}
	return &http.Client{
		Transport: transport,
		Timeout:   timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}, nil
}

// New returns a client for the AIdome at baseURL, which may include a path.
func New(baseURL string, key func() (string, error), httpClient *http.Client, userAgent string) (*Client, error) {
	base, err := url.Parse(baseURL)
	if err != nil {
		return nil, errors.New("the AIdome URL is not a valid URL")
	}
	return &Client{
		endpoint:  base.JoinPath(contract.Path).String(),
		key:       key,
		userAgent: userAgent,
		http:      httpClient,
	}, nil
}

// Fetch reads the document. etag is the value from the previous Result.
func (c *Client) Fetch(ctx context.Context, etag string) (Result, error) {
	key, err := c.key()
	if err != nil {
		return Result{}, &KeyError{Err: err}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint, http.NoBody)
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", c.userAgent)
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}

	resp, err := c.http.Do(req)
	if err != nil {
		return Result{}, err
	}
	defer func() {
		// Drain so the connection is reused.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
		_ = resp.Body.Close()
	}()

	switch {
	case resp.StatusCode == http.StatusNotModified && etag != "":
		return Result{ETag: etag}, nil
	case resp.StatusCode != http.StatusOK:
		return Result{}, statusError(resp)
	}

	var doc contract.Document
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&doc); err != nil {
		return Result{}, fmt.Errorf("%w: not a JSON telemetry document", ErrInvalidResponse)
	}
	if doc.SchemaVersion != contract.SchemaVersion {
		return Result{}, fmt.Errorf(
			"%w: AIdome sent contract version %d, this exporter reads version %d",
			ErrInvalidResponse, doc.SchemaVersion, contract.SchemaVersion,
		)
	}
	if doc.OrganizationID == "" {
		return Result{}, fmt.Errorf("%w: no organization_id", ErrInvalidResponse)
	}
	return Result{Document: &doc, ETag: resp.Header.Get("ETag")}, nil
}

func statusError(resp *http.Response) error {
	e := &StatusError{Status: resp.StatusCode}
	var body struct {
		Error string `json:"error"`
	}
	// Only a short machine code is kept; anything else is dropped.
	if json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body) == nil && errorCode.MatchString(body.Error) {
		e.Code = body.Error
	}
	if s, err := strconv.Atoi(resp.Header.Get("Retry-After")); err == nil && s > 0 {
		e.RetryAfter = time.Duration(s) * time.Second
	}
	return e
}
