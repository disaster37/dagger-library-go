// Package scan provides pure, Dagger-free helpers that build scanner argv and
// normalize scanner JSON reports. It deliberately imports no Dagger packages
// so it can be unit-tested without a Dagger engine session.
package scan

import (
	"fmt"
	"strings"
)

const (
	// MinTimeoutSeconds and MaxTimeoutSeconds bound every overall scan deadline.
	MinTimeoutSeconds = 1
	MaxTimeoutSeconds = 3600

	// GitleaksImage is the exact, digest-pinned gitleaks release image.
	//
	// Pin evidence (2026-12-24): the Docker Hub API listed v8.30.1 as the
	// latest stable zricethezav/gitleaks tag (last_updated 2026-03-21), and
	// `docker buildx imagetools inspect zricethezav/gitleaks:v8.30.1` resolved
	// the multi-arch index digest below. `docker run ... version` on the
	// digest-pinned image printed v8.30.1.
	GitleaksImage = "zricethezav/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f"

	// SemgrepImage is the exact, digest-pinned semgrep release image (non-root
	// variant; the image's default user is uid 1000 "semgrep").
	//
	// Pin evidence (2026-12-24): the Docker Hub API listed 1.190.0 as the
	// latest stable semgrep/semgrep tag (last_updated 2026-12-17), and
	// `docker buildx imagetools inspect semgrep/semgrep:1.190.0-nonroot`
	// resolved the multi-arch index digest below. `docker run ... --version`
	// on the digest-pinned image printed 1.190.0.
	SemgrepImage = "semgrep/semgrep:1.190.0-nonroot@sha256:450e7629f8bf35e13a25f1a0824c8cfebdebd08e7325823d8ac2cc8be189de45"

	// GitleaksFindingsExitCode is the dedicated exit code gitleaks returns when
	// leaks are found (passed via --exit-code). Exit 0 means clean, any other
	// code is operational.
	GitleaksFindingsExitCode = 10

	// Fixed paths inside the scan containers. Reports, logs, and configs are
	// always written outside the read-only source mount.
	SrcMountPath       = "/src"
	ReportPath         = "/tmp/scan-report.json"
	GitleaksConfigPath = "/tmp/gitleaks-config.toml"
	SemgrepRulesPath   = "/tmp/semgrep-rules.yaml"
	StdoutLogPath      = "/tmp/scan-stdout.log"
	StderrLogPath      = "/tmp/scan-stderr.log"

	// gitleaksBinary is the absolute path of the gitleaks binary in the pinned
	// image (verified with `which gitleaks` on the digest-pinned image).
	gitleaksBinary = "/usr/bin/gitleaks"

	// semgrepBinary is resolved through PATH in the pinned image.
	semgrepBinary = "semgrep"
)

// ValidateTimeout validates an overall scan deadline in seconds.
func ValidateTimeout(timeout int) error {
	if timeout < MinTimeoutSeconds || timeout > MaxTimeoutSeconds {
		return fmt.Errorf("scan: timeout must be between %d and %d seconds, got %d", MinTimeoutSeconds, MaxTimeoutSeconds, timeout)
	}
	return nil
}

// BuildGitleaksArgs returns the argv for a gitleaks working-tree (dir) or
// local Git history (git) scan. Every element is a fixed literal or a
// validated integer: no caller-controlled string ever reaches argv, so no
// shell interpolation is possible. Redaction (--redact=100) is defense in
// depth; the report normalizer additionally drops every non-allow-listed
// field because --redact does not cover Match excerpts or metadata.
func BuildGitleaksArgs(history bool, configPath string, timeout int, reportPath string) ([]string, error) {
	if err := ValidateTimeout(timeout); err != nil {
		return nil, err
	}
	mode := "dir"
	if history {
		mode = "git"
	}
	args := []string{
		gitleaksBinary, mode, SrcMountPath,
		"--no-banner",
		"--no-color",
		"--redact=100",
		"--report-format=json",
		"--report-path=" + reportPath,
		fmt.Sprintf("--exit-code=%d", GitleaksFindingsExitCode),
		fmt.Sprintf("--timeout=%d", timeout),
	}
	if configPath != "" {
		args = append(args, "--config="+configPath)
	}
	return args, nil
}

// BuildSemgrepArgs returns the argv for a semgrep scan with caller-supplied
// rules. Metrics are disabled both via --metrics=off and (module side) the
// SEMGREP_SEND_METRICS environment variable; no registry default ruleset and
// no API token are ever used. The argv is wrapped in coreutils timeout (present
// in the pinned image) to enforce the overall deadline: semgrep's own
// --timeout is per file, so it is aligned to the overall budget and must not
// be mistaken for the overall deadline.
func BuildSemgrepArgs(rulesPath string, reportPath string, timeout int) ([]string, error) {
	if err := ValidateTimeout(timeout); err != nil {
		return nil, err
	}
	argv := []string{
		semgrepBinary, "scan",
		"--config=" + rulesPath,
		"--json",
		"--json-output=" + reportPath,
		"--metrics=off",
		fmt.Sprintf("--timeout=%d", timeout),
		SrcMountPath,
	}
	return TimeoutWrap(timeout, argv), nil
}

// TimeoutWrap prefixes argv with coreutils timeout so the overall deadline is
// enforced by the OS, not by Go context cancellation (which does not reliably
// kill an already-running exec). Exit code 124 (or 137 after the kill grace)
// is classified as an operational timeout by ClassifyExit.
func TimeoutWrap(timeout int, argv []string) []string {
	wrapped := []string{"timeout", "-k", "5", fmt.Sprintf("%d", timeout)}
	return append(wrapped, argv...)
}

// ClassifyExit validates a scanner exit code. findingsCode is the dedicated
// findings exit code, or 0 when the scanner exits zero on findings (semgrep,
// gosec). Any code outside {0, findingsCode} is an operational error,
// including timeout kills (124/137). A findings-code exit with an empty
// report is a contract violation and also operational. Findings themselves
// are always determined by the normalized report, never by the exit code.
func ClassifyExit(scanner string, code int, findingsCode int, findings bool) error {
	if code == 0 {
		return nil
	}
	if findingsCode != 0 && code == findingsCode {
		if !findings {
			return fmt.Errorf("scan: %s exited with findings code %d but the report contains no findings", scanner, code)
		}
		return nil
	}
	if code == 124 || code == 137 {
		return fmt.Errorf("scan: %s timed out (exit code %d)", scanner, code)
	}
	return fmt.Errorf("scan: %s failed with exit code %d", scanner, code)
}

// stripMountPrefix removes the fixed source-mount prefix from a scanner
// reported path so normalized reports carry repository-relative paths.
func stripMountPrefix(path string) string {
	return strings.TrimPrefix(path, SrcMountPath+"/")
}
