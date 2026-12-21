// Package buildinfo describes the running binary.
package buildinfo

import "fmt"

// Set at link time with -ldflags -X.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

// Version returns the release version, or "dev" for a local build.
func Version() string { return version }

// String returns the version with its commit and build date.
func String() string {
	return fmt.Sprintf("%s (commit %s, built %s)", version, commit, date)
}
