// Package buildinfo describes the running binary.
package buildinfo

import (
	"fmt"
	"runtime/debug"
	"strings"
)

// Name is the command that people type. The full app's is "cot", so that both
// can be installed.
const Name = "cot-lite"

// Set at link time with -ldflags -X.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

// Version returns the release version, or "dev" for a local build.
func Version() string {
	if version != "dev" {
		return version
	}
	// "go install" sets no flags, but records the version of the module.
	if info, ok := debug.ReadBuildInfo(); ok && strings.HasPrefix(info.Main.Version, "v") {
		return strings.TrimPrefix(info.Main.Version, "v")
	}
	return version
}

// String returns the version with its commit and build date.
func String() string {
	if commit == "none" {
		return Version()
	}
	return fmt.Sprintf("%s (commit %s, built %s)", Version(), commit, date)
}
