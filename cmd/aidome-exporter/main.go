// Command aidome-exporter serves AIdome telemetry totals to Prometheus.
package main

import (
	"fmt"
	"os"
)

// version is set at build time with -ldflags.
var version = "dev"

func main() {
	fmt.Fprintf(os.Stderr, "aidome-exporter %s: not implemented yet\n", version)
	os.Exit(1)
}
