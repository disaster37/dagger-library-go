// A Dagger module providing language-neutral security scanners (secret
// detection with gitleaks, SAST with semgrep) that return normalized,
// allow-listed JSON reports.
//
// All scanners run against a read-only source mount with digest-pinned tool
// images, enforce an overall deadline, and never return raw scanner output:
// secret values, source excerpts, and scanner metadata are stripped from
// reports, and operational failures are reported as generic errors.
package main

import (
	"dagger/security/internal/dagger"
)

// ScanResult is the outcome of a completed security scan.
//
// A non-nil error always means the scan did not complete (invalid input,
// unavailable pinned tool or database, timeout, scanner crash, or a
// malformed/missing report). Findings are never reported as errors: callers
// must gate explicitly on the Findings field.
type ScanResult struct {
	// Report is the normalized, allow-listed JSON report. It is non-nil after
	// every completed scan, including clean scans. Secret values, source
	// excerpts, and sensitive metadata are never included.
	Report *dagger.File

	// Findings reports whether the completed scan found one or more issues.
	// This is not an infrastructure error.
	Findings bool
}

// Security dagger module.
type Security struct {
	// Source to scan.
	// +private
	Src *dagger.Directory
}

// New initializes the security dagger module.
func New(
	// Source to scan. Defaults to the caller's current directory.
	// +defaultPath="."
	src *dagger.Directory,
) *Security {
	return &Security{Src: src}
}
