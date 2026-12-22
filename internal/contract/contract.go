// Package contract holds the AIdome Telemetry API v1 document.
//
// The contract only ever gains fields and metrics within v1, so decoding
// ignores what it does not know.
package contract

import "time"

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

// Series is one label set and its value.
type Series struct {
	Labels map[string]string `json:"labels"`
	Value  float64           `json:"value"`
}
