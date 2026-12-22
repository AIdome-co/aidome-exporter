package contract

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"
)

// The example is a copy of the published one. Decoding it strictly fails when
// the example gains a field the types here do not carry.
func TestExampleMatchesTypes(t *testing.T) {
	data, err := os.ReadFile("../testdata/v1.example.json")
	if err != nil {
		t.Fatal(err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var doc Document
	if err := dec.Decode(&doc); err != nil {
		t.Fatalf("decode example: %v", err)
	}
	if doc.SchemaVersion != SchemaVersion {
		t.Errorf("schema_version = %d, want %d", doc.SchemaVersion, SchemaVersion)
	}
	if len(doc.Metrics) != 7 {
		t.Errorf("metrics = %d, want 7", len(doc.Metrics))
	}
	for _, m := range doc.Metrics {
		if m.Type != Counter || len(m.Series) == 0 || len(m.LabelNames) == 0 {
			t.Errorf("metric %s decoded incompletely: %+v", m.Name, m)
		}
	}
}
