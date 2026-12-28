// Package scan provides pure, Dagger-free helpers that build the trivy argv
// and normalize its JSON report. It deliberately imports no Dagger packages
// so it can be unit-tested without a Dagger engine session.
package scan

import (
	"fmt"
	"strings"
)

const (
	// MinTimeoutSeconds and MaxTimeoutSeconds bound the overall scan deadline.
	MinTimeoutSeconds = 1
	MaxTimeoutSeconds = 3600

	// TrivyImage is the exact, digest-pinned trivy release image.
	//
	// Pin evidence (2026-12-24): the Docker Hub API listed 0.77.0 as the latest
	// stable aquasec/trivy tag (last_updated 2026-12-01), and
	// `docker buildx imagetools inspect aquasec/trivy:0.77.0` resolved the
	// multi-arch index digest below. `docker run ... --version` on the
	// digest-pinned image printed 0.77.0.
	TrivyImage = "aquasec/trivy:0.77.0@sha256:6c905f47039ccead7e05e9c452b9a880e02d5a410d7eb6b70fa71fd9f7f54a36"

	// TrivyDBRepository is the digest-pinned trivy-db snapshot used for every
	// scan. trivy parses --db-repository values with go-containerregistry's
	// name.ParseReference, so a digest reference is accepted.
	//
	// Pin evidence (2026-12-24): an authenticated HEAD request to
	// https://ghcr.io/v2/aquasecurity/trivy-db/manifests/2 returned
	// docker-content-digest sha256:76557f9b5a777611e527f3334203d4fd0957989ea83d0961db1b796cf62acecf.
	// The full workflow was verified by scanning an alpine:3.16.0 Docker
	// archive with this exact --db-repository ref: the pinned DB downloaded
	// and 13 HIGH/CRITICAL vulnerabilities were reported. A DB download
	// failure exits non-zero (operational), never clean.
	//
	// WARNING: this freezes the vulnerability DB at the 2026-12-24 snapshot.
	// Newer CVEs are not detected until the pin is reviewed and bumped; the
	// ghcr.io/aquasecurity/trivy-db repository only publishes floating tags
	// (1, 2, latest), so the digest is the only immutable reference.
	TrivyDBRepository = "ghcr.io/aquasecurity/trivy-db:2@sha256:76557f9b5a777611e527f3334203d4fd0957989ea83d0961db1b796cf62acecf"

	// TrivyDBCacheKey keys the DB cache volume by the pinned DB digest so
	// cached data can never be shared across different DB snapshots. It
	// equals DBCacheKey(TrivyDBRepository).
	TrivyDBCacheKey = "trivy-db-76557f9b5a777611"

	// TrivyFindingsExitCode is the dedicated exit code trivy returns when
	// vulnerabilities are found (passed via --exit-code).
	TrivyFindingsExitCode = 10

	// Fixed paths inside the scan container. The image tarball is mounted
	// read-only at InputPath; the report and logs live outside it.
	InputPath     = "/tmp/scan-input.tar"
	ReportPath    = "/tmp/trivy-report.json"
	CacheDir      = "/root/.cache/trivy"
	StderrLogPath = "/tmp/scan-stderr.log"
)

// allowedSeverities is the allow-list for the severity argument.
var allowedSeverities = map[string]bool{
	"LOW":      true,
	"MEDIUM":   true,
	"HIGH":     true,
	"CRITICAL": true,
}

// ValidateTimeout validates an overall scan deadline in seconds.
func ValidateTimeout(timeout int) error {
	if timeout < MinTimeoutSeconds || timeout > MaxTimeoutSeconds {
		return fmt.Errorf("scan: timeout must be between %d and %d seconds, got %d", MinTimeoutSeconds, MaxTimeoutSeconds, timeout)
	}
	return nil
}

// ValidateSeverity parses a comma-separated severity list against the
// allow-list, normalizing case and dropping duplicates. Any value outside
// the allow-list is rejected, which is also the injection defense: no
// caller-controlled string ever reaches argv unvalidated.
func ValidateSeverity(severity string) (string, error) {
	if severity == "" {
		return "", fmt.Errorf("scan: severity must not be empty")
	}
	seen := make(map[string]bool)
	var out []string
	for _, part := range strings.Split(severity, ",") {
		part = strings.ToUpper(strings.TrimSpace(part))
		if !allowedSeverities[part] {
			return "", fmt.Errorf("scan: invalid severity %q: allowed values are LOW, MEDIUM, HIGH, CRITICAL", part)
		}
		if !seen[part] {
			seen[part] = true
			out = append(out, part)
		}
	}
	return strings.Join(out, ","), nil
}

// ValidateDBRepository validates a trivy-db repository reference. Only
// digest-pinned references (name@sha256:<64 hex chars>) are accepted;
// floating tags (including the repository's own :1/:2/:latest) are rejected
// so the scanned vulnerability DB is always an immutable, reviewed snapshot.
// This is also the injection defense: no caller-controlled string reaches
// argv unless it is a well-formed digest reference.
func ValidateDBRepository(repo string) (string, error) {
	if repo == "" {
		return "", fmt.Errorf("scan: db repository must not be empty")
	}
	if len(repo) > 512 {
		return "", fmt.Errorf("scan: db repository reference is too long")
	}
	if strings.ContainsAny(repo, " \t\n\r;&|`$()\\\"'") {
		return "", fmt.Errorf("scan: db repository contains invalid characters")
	}
	const marker = "@sha256:"
	i := strings.Index(repo, marker)
	if i < 0 || len(repo) != i+len(marker)+64 {
		return "", fmt.Errorf("scan: db repository must be digest-pinned (name@sha256:<64 hex chars>)")
	}
	for _, c := range repo[i+len(marker):] {
		if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f') {
			return "", fmt.Errorf("scan: db repository digest is not valid lowercase hex")
		}
	}
	return repo, nil
}

// DBCacheKey derives the DB cache volume key from the pinned digest so
// cached DB data is never shared across different DB snapshots.
func DBCacheKey(dbRepository string) string {
	const marker = "@sha256:"
	i := strings.Index(dbRepository, marker)
	digest := ""
	if i >= 0 && len(dbRepository) >= i+len(marker)+16 {
		digest = dbRepository[i+len(marker) : i+len(marker)+16]
	}
	return "trivy-db-" + digest
}

// BuildTrivyArgs returns the argv for a trivy image scan of the exported
// Docker-compatible tarball. Vulnerability scanning only (--scanners=vuln);
// no fs/config/secret modes. The overall deadline uses trivy's native
// --timeout (the alpine-based pinned image ships busybox timeout, whose
// kill exit code is 143 rather than 124, so the native flag is the reliable
// deadline); a DB download or scan failure exits non-zero and is operational.
func BuildTrivyArgs(severity string, timeout int, dbRepository string) ([]string, error) {
	sev, err := ValidateSeverity(severity)
	if err != nil {
		return nil, err
	}
	if err := ValidateTimeout(timeout); err != nil {
		return nil, err
	}
	db, err := ValidateDBRepository(dbRepository)
	if err != nil {
		return nil, err
	}
	return []string{
		"trivy", "image",
		"--input", InputPath,
		"--scanners", "vuln",
		"--db-repository", db,
		"--cache-dir", CacheDir,
		"--format", "json",
		"--severity", sev,
		fmt.Sprintf("--exit-code=%d", TrivyFindingsExitCode),
		fmt.Sprintf("--timeout=%ds", timeout),
	}, nil
}

// ClassifyExit validates a trivy exit code. Exit 0 is clean, the dedicated
// findings code is accepted only with findings present in the validated
// report, and any other code (including DB download failures and timeouts)
// is operational. Findings are always determined by the normalized report.
func ClassifyExit(code int, findings bool) error {
	if code == 0 {
		return nil
	}
	if code == TrivyFindingsExitCode {
		if !findings {
			return fmt.Errorf("scan: trivy exited with findings code %d but the report contains no matching vulnerabilities", TrivyFindingsExitCode)
		}
		return nil
	}
	if code == 124 || code == 137 {
		return fmt.Errorf("scan: trivy timed out (exit code %d)", code)
	}
	return fmt.Errorf("scan: trivy failed with exit code %d", code)
}
