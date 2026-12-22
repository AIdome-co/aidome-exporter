// Package collector turns polled documents into Prometheus metrics.
//
// Values are passed through as AIdome sends them: the exporter never adds up
// or accumulates anything.
package collector

import (
	"log/slog"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/prometheus/client_golang/prometheus"

	"github.com/AIdome-co/aidome-exporter/internal/contract"
	"github.com/AIdome-co/aidome-exporter/internal/poller"
)

// OrganizationLabel is added to every contract series.
const OrganizationLabel = "organization"

const exporterPrefix = "aidome_exporter_"

var (
	metricName = regexp.MustCompile(`^aidome_[a-z0-9_]+$`)
	labelName  = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9_]*$`)
)

func health(name, help string, labels ...string) *prometheus.Desc {
	return prometheus.NewDesc(exporterPrefix+name, help, append([]string{"target"}, labels...), nil)
}

var (
	upDesc       = health("up", "1 while the target has values no older than the staleness limit.")
	errorsDesc   = health("scrape_errors_total", "Failed reads of AIdome, by reason.", "reason")
	durationDesc = health("poll_duration_seconds", "How long the last read of AIdome took.")
	ageDesc      = health("cache_age_seconds", "Time since AIdome last answered successfully.")
	expiryDesc   = health("token_expiry_timestamp_seconds", "When the key expires.")
	rollupDesc   = health("rollup_updated_timestamp_seconds", "When AIdome last finished counting.")
	targetDesc   = health("target_info", "The organization a target reads.", OrganizationLabel)
	buildDesc    = prometheus.NewDesc(exporterPrefix+"build_info", "The exporter build.",
		[]string{"version", "goversion", "contract_version"}, nil)
)

// Collector publishes health metrics and the contract metrics.
type Collector struct {
	states  []func() poller.State
	allow   []string
	version string
	logger  *slog.Logger
	warned  sync.Map
}

// New returns a Collector. allow lists the contract metrics to publish; empty
// publishes all.
func New(states []func() poller.State, allow []string, version string, logger *slog.Logger) *Collector {
	return &Collector{states: states, allow: allow, version: version, logger: logger}
}

// Describe sends nothing: the contract may gain metrics at any time, so the
// collector is unchecked.
func (c *Collector) Describe(chan<- *prometheus.Desc) {}

// family is the first definition seen of a metric, which every target must match.
type family struct {
	desc   *prometheus.Desc
	labels []string
	kind   string
}

// Collect implements prometheus.Collector.
func (c *Collector) Collect(ch chan<- prometheus.Metric) {
	ch <- prometheus.MustNewConstMetric(buildDesc, prometheus.GaugeValue, 1,
		c.version, runtime.Version(), "v"+strconv.Itoa(contract.SchemaVersion))

	families := map[string]family{}
	organizations := map[string]string{}
	for _, state := range c.states {
		s := state()
		c.collectHealth(ch, &s)
		if s.Document == nil {
			continue
		}
		// Two keys of one organization would publish the same series twice.
		if first, ok := organizations[s.Organization]; ok {
			c.warnOnce("org:"+s.Target, "Two targets read the same organization; publishing it once",
				"target", s.Target, "same_as", first)
			continue
		}
		organizations[s.Organization] = s.Target
		for i := range s.Document.Metrics {
			c.collectMetric(ch, families, s.Organization, &s.Document.Metrics[i])
		}
	}
}

func (c *Collector) collectHealth(ch chan<- prometheus.Metric, s *poller.State) {
	gauge := func(d *prometheus.Desc, v float64, labels ...string) {
		ch <- prometheus.MustNewConstMetric(d, prometheus.GaugeValue, v, append([]string{s.Target}, labels...)...)
	}
	up := 0.0
	if s.Up {
		up = 1
	}
	gauge(upDesc, up)
	for _, reason := range poller.Reasons {
		ch <- prometheus.MustNewConstMetric(errorsDesc, prometheus.CounterValue, s.Errors[reason], s.Target, reason)
	}
	if s.Attempted {
		gauge(durationDesc, s.Duration.Seconds())
	}
	if s.HasCache {
		gauge(ageDesc, s.CacheAge.Seconds())
	}
	if s.KeyExpiresAt != nil {
		gauge(expiryDesc, float64(s.KeyExpiresAt.Unix()))
	}
	if s.RollupAt != nil {
		gauge(rollupDesc, float64(s.RollupAt.Unix()))
	}
	if s.Organization != "" {
		gauge(targetDesc, 1, s.Organization)
	}
}

func (c *Collector) collectMetric(ch chan<- prometheus.Metric, families map[string]family, organization string, m *contract.Metric) {
	if len(c.allow) > 0 && !slices.Contains(c.allow, m.Name) {
		return
	}
	f, ok := families[m.Name]
	if !ok {
		if !c.usable(m) {
			return
		}
		f = family{
			desc:   prometheus.NewDesc(m.Name, m.Help, append(slices.Clone(m.LabelNames), OrganizationLabel), nil),
			labels: m.LabelNames,
			kind:   m.Type,
		}
		families[m.Name] = f
	} else if f.kind != m.Type || !slices.Equal(f.labels, m.LabelNames) {
		c.warnOnce("conflict:"+m.Name, "Targets define a metric differently; publishing the first definition",
			"metric", m.Name)
		return
	}

	valueType := prometheus.CounterValue
	if f.kind == contract.Gauge {
		valueType = prometheus.GaugeValue
	}
	seen := map[string]bool{}
	for _, series := range m.Series {
		values := make([]string, 0, len(f.labels)+1)
		for _, name := range f.labels {
			values = append(values, series.Labels[name])
		}
		values = append(values, organization)
		id := strings.Join(values, "\xff")
		if seen[id] || series.Value < 0 {
			c.warnOnce("series:"+m.Name, "Skipping a repeated or negative series", "metric", m.Name)
			continue
		}
		seen[id] = true
		metric, err := prometheus.NewConstMetric(f.desc, valueType, series.Value, values...)
		if err != nil {
			c.warnOnce("value:"+m.Name, "Skipping an unusable series", "metric", m.Name, "err", err)
			continue
		}
		ch <- metric
	}
}

// usable reports whether a metric definition can be published.
func (c *Collector) usable(m *contract.Metric) bool {
	ok := metricName.MatchString(m.Name) && !strings.HasPrefix(m.Name, exporterPrefix) &&
		(m.Type == contract.Counter || m.Type == contract.Gauge)
	for i, name := range m.LabelNames {
		ok = ok && labelName.MatchString(name) && name != OrganizationLabel && !slices.Contains(m.LabelNames[:i], name)
	}
	if !ok {
		c.warnOnce("unusable:"+m.Name, "Skipping a metric this exporter cannot publish",
			"metric", m.Name, "type", m.Type)
	}
	return ok
}

// warnOnce logs a data problem once, not on every scrape.
func (c *Collector) warnOnce(id, msg string, args ...any) {
	if _, done := c.warned.LoadOrStore(id, true); !done {
		c.logger.Warn(msg, args...)
	}
}
