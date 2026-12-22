// Package poller keeps the last good document for one organization.
//
// Scrapes never call AIdome: they read what the poller last fetched.
package poller

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"sync"
	"time"

	"github.com/AIdome-co/aidome-exporter/internal/client"
	"github.com/AIdome-co/aidome-exporter/internal/contract"
)

// Reasons a poll fails, used as a label.
const (
	ReasonAuth            = "auth"
	ReasonRateLimited     = "rate_limited"
	ReasonHTTP            = "http"
	ReasonNetwork         = "network"
	ReasonInvalidResponse = "invalid_response"
	ReasonKey             = "key"
)

// Reasons lists every failure reason.
var Reasons = []string{ReasonAuth, ReasonRateLimited, ReasonHTTP, ReasonNetwork, ReasonInvalidResponse, ReasonKey}

// maxBackoff is the longest wait after repeated failures.
const maxBackoff = 5 * time.Minute

// maxRetryAfter is the longest wait AIdome can ask for with Retry-After.
const maxRetryAfter = time.Hour

// Fetcher reads the document. *client.Client implements it.
type Fetcher interface {
	Fetch(ctx context.Context, etag string) (client.Result, error)
}

// State is what the collector publishes for one target.
type State struct {
	Target string
	// Up is true while there is a document no older than the staleness limit.
	Up bool
	// Document is nil unless Up.
	Document *contract.Document
	// Attempted is true once a first poll has finished, whatever its outcome.
	Attempted    bool
	Polls        float64
	CacheAge     time.Duration
	HasCache     bool
	Duration     time.Duration
	KeyExpiresAt *time.Time
	Organization string
	RollupAt     *time.Time
	Errors       map[string]float64
}

// Options configure a Poller.
type Options struct {
	Target    string
	Fetcher   Fetcher
	Interval  time.Duration
	Staleness time.Duration
	Logger    *slog.Logger
	Now       func() time.Time
}

// Poller polls one target.
type Poller struct {
	opts Options

	mu           sync.Mutex
	document     *contract.Document
	fetchedAt    time.Time
	etag         string
	attempted    bool
	polls        float64
	duration     time.Duration
	failures     int
	errors       map[string]float64
	keyExpiresAt *time.Time
	organization string
}

// New returns a Poller that has not polled yet.
func New(o Options) *Poller {
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.New(slog.DiscardHandler)
	}
	p := &Poller{opts: o, errors: map[string]float64{}}
	for _, r := range Reasons {
		p.errors[r] = 0
	}
	return p
}

// Run polls until ctx ends.
func (p *Poller) Run(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
			timer.Reset(p.Poll(ctx))
		}
	}
}

// Poll fetches once and returns how long to wait before the next poll.
func (p *Poller) Poll(ctx context.Context) time.Duration {
	p.mu.Lock()
	etag := p.etag
	if p.document == nil {
		etag = ""
	}
	p.mu.Unlock()

	start := p.opts.Now()
	res, err := p.opts.Fetcher.Fetch(ctx, etag)
	end := p.opts.Now()

	if ctx.Err() != nil {
		return p.opts.Interval
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	p.attempted = true
	p.polls++
	p.duration = end.Sub(start)
	log := p.opts.Logger.With("target", p.opts.Target)

	if err != nil {
		return p.failed(log, err)
	}

	if res.Document != nil {
		p.document = res.Document
		p.organization = res.Document.OrganizationID
		p.keyExpiresAt = res.Document.Key.ExpiresAt
	}
	p.etag = res.ETag
	p.fetchedAt = end
	if p.failures > 0 {
		log.Info("Reading AIdome works again", "failed_polls", p.failures)
	}
	p.failures = 0
	return p.opts.Interval
}

// failed records a failed poll. The caller holds the lock.
func (p *Poller) failed(log *slog.Logger, err error) time.Duration {
	reason, retryAfter := classify(err)
	p.errors[reason]++
	p.failures++

	// A refused key must stop publishing at once: it may have been revoked.
	if reason == ReasonAuth {
		p.document = nil
		p.etag = ""
		log.Error("AIdome refused the key; check that it exists, has not expired and was not revoked", "err", err)
	} else {
		log.Warn("Reading AIdome failed", "reason", reason, "err", err)
	}

	wait := p.opts.Interval << min(p.failures, 6)
	wait = min(wait, max(maxBackoff, p.opts.Interval))
	// One bad Retry-After value must not stop polling for days.
	return max(wait, min(retryAfter, maxRetryAfter))
}

func classify(err error) (reason string, retryAfter time.Duration) {
	var se *client.StatusError
	var ke *client.KeyError
	switch {
	case errors.As(err, &ke):
		return ReasonKey, 0
	case errors.As(err, &se):
		switch se.Status {
		case http.StatusUnauthorized, http.StatusForbidden:
			return ReasonAuth, se.RetryAfter
		case http.StatusTooManyRequests:
			return ReasonRateLimited, se.RetryAfter
		}
		return ReasonHTTP, se.RetryAfter
	case errors.Is(err, client.ErrInvalidResponse):
		return ReasonInvalidResponse, 0
	}
	return ReasonNetwork, 0
}

// State returns a snapshot for publishing.
func (p *Poller) State() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	s := State{
		Target:       p.opts.Target,
		Attempted:    p.attempted,
		Polls:        p.polls,
		Duration:     p.duration,
		KeyExpiresAt: p.keyExpiresAt,
		Organization: p.organization,
		Errors:       maps.Clone(p.errors),
	}
	if p.document == nil {
		return s
	}
	s.HasCache = true
	s.CacheAge = p.opts.Now().Sub(p.fetchedAt)
	s.RollupAt = p.document.RollupUpdatedAt
	if s.CacheAge <= p.opts.Staleness {
		s.Up = true
		// Documents are replaced, never changed, so sharing one is safe.
		s.Document = p.document
	}
	return s
}
