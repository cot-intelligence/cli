// Package buildinfo describes the running binary.
package buildinfo

import (
	"fmt"
	"runtime/debug"
	"strings"
)

// Name is the command that people type, and Alias another name for it. The full
// app has a command called "cot" too, and with both installed that one may run.
const (
	Name  = "cot"
	Alias = "cot-cli"
)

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
