package poller

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/AIdome-co/aidome-exporter/internal/client"
	"github.com/AIdome-co/aidome-exporter/internal/contract"
)

type fake struct {
	result client.Result
	err    error
	etags  []string
}

func (f *fake) Fetch(_ context.Context, etag string) (client.Result, error) {
	f.etags = append(f.etags, etag)
	return f.result, f.err
}

type clock struct{ now time.Time }

func (c *clock) Now() time.Time { return c.now }

func setup() (*Poller, *fake, *clock) {
	expires := time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	f := &fake{result: client.Result{
		ETag:     `"a"`,
		Document: &contract.Document{OrganizationID: "org", Key: contract.Key{ExpiresAt: &expires}},
	}}
	c := &clock{now: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	p := New(Options{Target: "t", Fetcher: f, Interval: time.Minute, Staleness: 5 * time.Minute, Now: c.Now})
	return p, f, c
}

func TestBeforeTheFirstPoll(t *testing.T) {
	p, _, _ := setup()
	if s := p.State(); s.Up || s.Attempted || s.HasCache || len(s.Errors) != len(Reasons) {
		t.Fatalf("state = %+v", s)
	}
}

func TestSuccessThenNotModified(t *testing.T) {
	p, f, c := setup()
	if wait := p.Poll(context.Background()); wait != time.Minute {
		t.Errorf("wait = %s", wait)
	}
	c.now = c.now.Add(time.Minute)
	f.result = client.Result{ETag: `"a"`}
	p.Poll(context.Background())

	s := p.State()
	if !s.Up || s.Document == nil || s.CacheAge != 0 || s.Organization != "org" || s.KeyExpiresAt == nil {
		t.Fatalf("state = %+v", s)
	}
	if f.etags[0] != "" || f.etags[1] != `"a"` {
		t.Errorf("etags = %q", f.etags)
	}
}

func TestOutageKeepsValuesUntilStale(t *testing.T) {
	p, f, c := setup()
	p.Poll(context.Background())
	f.err = errors.New("connection refused")

	c.now = c.now.Add(3 * time.Minute)
	p.Poll(context.Background())
	if s := p.State(); !s.Up || s.CacheAge != 3*time.Minute || s.Errors[ReasonNetwork] != 1 {
		t.Fatalf("inside the limit: %+v", s)
	}

	c.now = c.now.Add(3 * time.Minute)
	s := p.State()
	if s.Up || s.Document != nil || !s.HasCache || s.CacheAge != 6*time.Minute {
		t.Fatalf("past the limit: %+v", s)
	}

	f.err = nil
	p.Poll(context.Background())
	if s := p.State(); !s.Up {
		t.Fatalf("after recovery: %+v", s)
	}
}

func TestRefusedKeyStopsPublishingAtOnce(t *testing.T) {
	p, f, _ := setup()
	p.Poll(context.Background())
	f.err = &client.StatusError{Status: 401, Code: "invalid_token"}
	p.Poll(context.Background())

	s := p.State()
	if s.Up || s.Document != nil || s.HasCache || s.Errors[ReasonAuth] != 1 {
		t.Fatalf("state = %+v", s)
	}
	// The expiry stays, so an alert on it still has a value.
	if s.KeyExpiresAt == nil {
		t.Error("the key expiry was dropped")
	}
	f.err = nil
	p.Poll(context.Background())
	if got := f.etags[len(f.etags)-1]; got != "" {
		t.Errorf("etag after a dropped document = %q", got)
	}
}

func TestReasons(t *testing.T) {
	tests := map[string]error{
		ReasonAuth:            &client.StatusError{Status: 403},
		ReasonRateLimited:     &client.StatusError{Status: 429},
		ReasonHTTP:            &client.StatusError{Status: 500},
		ReasonInvalidResponse: fmt.Errorf("%w: x", client.ErrInvalidResponse),
		ReasonKey:             &client.KeyError{Err: errors.New("empty")},
		ReasonNetwork:         errors.New("timeout"),
	}
	for want, err := range tests {
		if got, _ := classify(err); got != want {
			t.Errorf("classify(%v) = %s, want %s", err, got, want)
		}
	}
}

func TestBackoff(t *testing.T) {
	p, f, _ := setup()
	f.err = errors.New("down")
	for _, want := range []time.Duration{2, 4, 5, 5} {
		if got := p.Poll(context.Background()); got != want*time.Minute {
			t.Errorf("wait = %s, want %dm", got, want)
		}
	}
	f.err = &client.StatusError{Status: 429, RetryAfter: time.Hour}
	if got := p.Poll(context.Background()); got != time.Hour {
		t.Errorf("wait = %s, want the Retry-After", got)
	}
	f.err = &client.StatusError{Status: 429, RetryAfter: 72 * time.Hour}
	if got := p.Poll(context.Background()); got != time.Hour {
		t.Errorf("wait = %s, want the Retry-After cut to 1h", got)
	}
}

func TestRunStops(*testing.T) {
	p, _, _ := setup()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { p.Run(ctx); close(done) }()
	for !p.State().Attempted {
		time.Sleep(time.Millisecond)
	}
	cancel()
	<-done
}
