package collector

import (
	"encoding/json"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/AIdome-co/aidome-exporter/internal/contract"
	"github.com/AIdome-co/aidome-exporter/internal/poller"
)

func example(t *testing.T) *contract.Document {
	t.Helper()
	data, err := os.ReadFile("../testdata/v1.example.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc contract.Document
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	return &doc
}

func up(target string, doc *contract.Document) func() poller.State {
	return func() poller.State {
		return poller.State{Target: target, Up: true, Attempted: true, Document: doc, Organization: doc.OrganizationID}
	}
}

func newCollector(allow []string, states ...func() poller.State) *Collector {
	return New(states, allow, "test", "abc123", slog.New(slog.DiscardHandler))
}

func gather(t *testing.T, c prometheus.Collector) map[string]int {
	t.Helper()
	reg := prometheus.NewRegistry()
	reg.MustRegister(c)
	families, err := reg.Gather()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, f := range families {
		out[f.GetName()] = len(f.GetMetric())
	}
	return out
}

func TestEveryContractFieldIsPublished(t *testing.T) {
	doc := example(t)
	c := newCollector(nil, up("t", doc))
	got := gather(t, c)
	for _, m := range doc.Metrics {
		if got[m.Name] != len(m.Series) {
			t.Errorf("%s: %d series, want %d", m.Name, got[m.Name], len(m.Series))
		}
	}
	want := `
# HELP aidome_requests_blocked_total Requests stopped by a policy (outcome: blocked or refused).
# TYPE aidome_requests_blocked_total counter
aidome_requests_blocked_total{organization="default",outcome="blocked"} 40
aidome_requests_blocked_total{organization="default",outcome="refused"} 2
`
	if err := testutil.CollectAndCompare(c, strings.NewReader(want), "aidome_requests_blocked_total"); err != nil {
		t.Error(err)
	}
}

func TestHealthMetrics(t *testing.T) {
	expires := time.Unix(2000, 0)
	rollup := time.Unix(1000, 0)
	c := newCollector(nil, func() poller.State {
		return poller.State{
			Target: "t", Attempted: true, HasCache: true, CacheAge: 90 * time.Second, Duration: time.Second,
			KeyExpiresAt: &expires, RollupAt: &rollup, Organization: "org",
			Errors: map[string]float64{poller.ReasonNetwork: 3},
		}
	})
	want := `
# HELP aidome_exporter_cache_age_seconds Time since AIdome last answered successfully.
# TYPE aidome_exporter_cache_age_seconds gauge
aidome_exporter_cache_age_seconds{target="t"} 90
# HELP aidome_exporter_token_expiry_timestamp_seconds When the key expires.
# TYPE aidome_exporter_token_expiry_timestamp_seconds gauge
aidome_exporter_token_expiry_timestamp_seconds{target="t"} 2000
# HELP aidome_exporter_up 1 while the target has values no older than the staleness limit.
# TYPE aidome_exporter_up gauge
aidome_exporter_up{target="t"} 0
`
	names := []string{"aidome_exporter_up", "aidome_exporter_cache_age_seconds", "aidome_exporter_token_expiry_timestamp_seconds"}
	if err := testutil.CollectAndCompare(c, strings.NewReader(want), names...); err != nil {
		t.Error(err)
	}
	got := gather(t, c)
	if got["aidome_exporter_scrape_errors_total"] != len(poller.Reasons) || got["aidome_exporter_build_info"] != 1 ||
		got["aidome_exporter_target_info"] != 1 || got["aidome_exporter_rollup_updated_timestamp_seconds"] != 1 {
		t.Errorf("families = %v", got)
	}
}

func TestSeveralOrganizations(t *testing.T) {
	a, b := example(t), example(t)
	b.OrganizationID = "other"
	got := gather(t, newCollector(nil, up("a", a), up("b", b), up("again", a)))
	if got["aidome_requests_blocked_total"] != 4 {
		t.Errorf("series = %d, want 4", got["aidome_requests_blocked_total"])
	}
}

func TestConflictingDefinitionsKeepTheFirst(t *testing.T) {
	a, b := example(t), example(t)
	b.OrganizationID = "other"
	b.Metrics[2].LabelNames = []string{"outcome", "extra"}
	got := gather(t, newCollector(nil, up("a", a), up("b", b)))
	if got["aidome_requests_blocked_total"] != 2 {
		t.Errorf("series = %d, want 2", got["aidome_requests_blocked_total"])
	}
}

func TestAllowList(t *testing.T) {
	got := gather(t, newCollector([]string{"aidome_llm_cost_usd_total"}, up("t", example(t))))
	if got["aidome_llm_cost_usd_total"] != 1 || got["aidome_llm_calls_total"] != 0 {
		t.Errorf("families = %v", got)
	}
}

func TestUnusableDataDoesNotBreakAScrape(t *testing.T) {
	series := []contract.Series{{Labels: map[string]string{}, Value: 1}}
	doc := &contract.Document{OrganizationID: "o", Metrics: []contract.Metric{
		{Name: "go_goroutines", Type: "counter", Series: series},
		{Name: "aidome_exporter_up", Type: "gauge", Series: series},
		{Name: "aidome_histogram", Type: "histogram", Series: series},
		{Name: "aidome_org_total", Type: "counter", LabelNames: []string{"organization"}, Series: series},
		{Name: "aidome_twice_total", Type: "counter", LabelNames: []string{"a", "a"}, Series: series},
		{Name: "aidome_new_gauge", Type: "gauge", LabelNames: []string{"a"}, Series: []contract.Series{
			{Labels: map[string]string{"a": "x"}, Value: 1},
			{Labels: map[string]string{"a": "x"}, Value: 2},
			{Labels: map[string]string{"a": "y"}, Value: -1},
		}},
	}}
	got := gather(t, newCollector(nil, up("t", doc)))
	for _, name := range []string{"go_goroutines", "aidome_histogram", "aidome_org_total", "aidome_twice_total"} {
		if got[name] != 0 {
			t.Errorf("%s was published", name)
		}
	}
	if got["aidome_new_gauge"] != 1 {
		t.Errorf("aidome_new_gauge = %d series, want 1", got["aidome_new_gauge"])
	}
}

func TestSkippedSeriesAreCounted(t *testing.T) {
	series := []contract.Series{{Labels: map[string]string{}, Value: 1}}
	bad := &contract.Document{OrganizationID: "o", Metrics: []contract.Metric{
		{Name: "aidome_histogram", Type: "histogram", Series: series},
		{Name: "aidome_new_gauge", Type: "gauge", Series: []contract.Series{{Value: -1}}},
	}}
	want := `
# HELP aidome_exporter_skipped_series Series AIdome sent that are not published because they are unusable.
# TYPE aidome_exporter_skipped_series gauge
aidome_exporter_skipped_series{target="bad"} 2
aidome_exporter_skipped_series{target="copy"} 2
`
	c := newCollector(nil, up("bad", bad), up("copy", bad))
	if err := testutil.CollectAndCompare(c, strings.NewReader(want), "aidome_exporter_skipped_series"); err != nil {
		t.Error(err)
	}
}

func TestMisspelledAllowedNameIsReportedOnce(t *testing.T) {
	var log strings.Builder
	waiting := func() poller.State { return poller.State{Target: "late"} }
	allow := []string{"aidome_llm_cost_usd_total", "aidome_llm_cots_total"}
	logger := slog.New(slog.NewTextHandler(&log, nil))

	// Nothing is said while a target has not answered: it may send the name.
	gather(t, New([]func() poller.State{up("t", example(t)), waiting}, allow, "test", "r", logger))
	if log.Len() != 0 {
		t.Errorf("log = %s", log.String())
	}
	c := New([]func() poller.State{up("t", example(t))}, allow, "test", "r", logger)
	gather(t, c)
	gather(t, c)
	if strings.Count(log.String(), "check the spelling") != 1 || !strings.Contains(log.String(), "aidome_llm_cots_total") {
		t.Errorf("log = %s", log.String())
	}
}
