// Package contract holds the AIdome Telemetry API v1 document.
//
// The contract only ever gains fields and metrics within v1, so decoding
// ignores what it does not know.
package contract

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// SchemaVersion is the only contract version this exporter understands.
const SchemaVersion = 1

// Path is where the Telemetry API lives below an AIdome base URL.
const Path = "api/v1/telemetry/metrics"

// Metric types.
const (
	Counter = "counter"
	Gauge   = "gauge"
)

// Document is one organization's running totals.
type Document struct {
	SchemaVersion   int        `json:"schema_version"`
	GeneratedAt     time.Time  `json:"generated_at"`
	OrganizationID  string     `json:"organization_id"`
	RollupUpdatedAt *time.Time `json:"rollup_updated_at"`
	Key             Key        `json:"key"`
	Metrics         []Metric   `json:"metrics"`
}

// Key describes the key that read the document.
type Key struct {
	ID        string     `json:"id"`
	ExpiresAt *time.Time `json:"expires_at"`
}

// Metric is one metric family.
type Metric struct {
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Unit       string   `json:"unit"`
	Help       string   `json:"help"`
	LabelNames []string `json:"label_names"`
	Series     []Series `json:"series"`
}

// Validate reports whether the fields v1 requires are present. A partial
// document must not replace a good one: its metrics would disappear.
// An empty list is complete; a missing or null one is not.
func (d *Document) Validate() error {
	switch {
	case d.OrganizationID == "":
		return errors.New("no organization_id")
	case d.GeneratedAt.IsZero():
		return errors.New("no generated_at")
	case d.Key.ID == "":
		return errors.New("no key.id")
	case d.Metrics == nil:
		return errors.New("no metrics")
	}
	for i := range d.Metrics {
		m := &d.Metrics[i]
		if m.Name == "" || m.Type == "" || m.LabelNames == nil || m.Series == nil {
			return fmt.Errorf("metric %d is incomplete", i)
		}
	}
	return nil
}

// Series is one label set and its value.
type Series struct {
	Labels map[string]string `json:"labels"`
	Value  float64           `json:"value"`
}

// UnmarshalJSON requires both fields: a missing value would otherwise read as
// zero, which Prometheus takes for a counter reset.
func (s *Series) UnmarshalJSON(data []byte) error {
	var raw struct {
		Labels map[string]string `json:"labels"`
		Value  *float64          `json:"value"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	if raw.Labels == nil || raw.Value == nil {
		return errors.New("a series has no labels or no value")
	}
	s.Labels, s.Value = raw.Labels, *raw.Value
	return nil
}
