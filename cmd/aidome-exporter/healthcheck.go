package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"strings"
	"time"
)

// healthcheck asks a running exporter whether it answers. The minimal image
// has no shell, so the binary checks itself.
//
// For liveness, any answer below 500 counts: with TLS or a password on, the
// server refuses this plain request, which still shows that it is serving.
// A refusal says nothing about readiness, so /-/ready must answer 200.
func healthcheck(ctx context.Context, url string, listen []string) error {
	if url == "" {
		if len(listen) == 0 {
			return errors.New("no listen address; pass --url")
		}
		host, port, err := net.SplitHostPort(listen[0])
		if err != nil {
			return fmt.Errorf("listen address: %w", err)
		}
		if ip := net.ParseIP(host); host == "" || (ip != nil && ip.IsUnspecified()) {
			host = "127.0.0.1"
		}
		url = "http://" + net.JoinHostPort(host, port) + "/-/healthy"
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, http.NoBody)
	if err != nil {
		return err
	}
	// The exporter is local, so a proxy set for reaching AIdome is not used.
	direct := &http.Client{Transport: &http.Transport{Proxy: nil}}
	resp, err := direct.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()
	ready := strings.HasSuffix(req.URL.Path, "/-/ready")
	if resp.StatusCode >= http.StatusInternalServerError || (ready && resp.StatusCode != http.StatusOK) {
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	return nil
}
