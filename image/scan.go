package main

import (
	"context"
	"fmt"

	"dagger/image/internal/dagger"
	"dagger/image/internal/scan"
)

// ScanResult is the outcome of a completed security scan.
//
// A non-nil error always means the scan did not complete (invalid input,
// unavailable pinned tool or database, timeout, scanner crash, or a
// malformed/missing report). Findings are never reported as errors: callers
// must gate explicitly on the Findings field.
type ScanResult struct {
	// Report is the normalized, allow-listed JSON report. It is non-nil after
	// every completed scan, including clean scans. Image config, environment,
	// history, repo tags/digests, and scanner metadata are never included.
	Report *dagger.File

	// Findings reports whether the completed scan found one or more issues.
	// This is not an infrastructure error.
	Findings bool
}

// Scan scans the actual built container for vulnerabilities with the exact
// digest-pinned trivy release and the digest-pinned trivy-db snapshot.
//
// The built container is exported as a Docker-compatible tarball
// (AsTarball with Docker media types) and scanned via --input; no registry
// push and no mutable tag is involved. Vulnerability scanning only
// (--scanners=vuln). The trivy-db snapshot is always digest-pinned: the
// default is the reviewed pin below, overridable via dbRepository with any
// other digest-pinned snapshot — floating tags are rejected, so a newer DB
// can be adopted by review without code changes, and the DB cache volume is
// keyed by the effective digest. A DB download failure exits non-zero and is
// returned as an operational error, never as a clean scan.
//
// The returned report is normalized to target plus vulnerability
// ID/package/installed/fixed version/severity/title fields only, re-filtered
// to the requested severities; image metadata and scanner internals are
// always dropped. The overall deadline uses trivy's native --timeout (the
// alpine-based pinned image ships busybox timeout, whose kill exit code is
// 143 rather than 124, so the native flag is the reliable deadline).
func (m *ImageBuild) Scan(
	ctx context.Context,
	// Comma-separated allow-listed severities: LOW, MEDIUM, HIGH, CRITICAL.
	// +optional
	// +default="HIGH,CRITICAL"
	severity string,
	// Overall scan deadline in seconds; valid range 1..3600.
	// +optional
	// +default=600
	timeout int,
	// Optional trivy-db repository override; must be digest-pinned
	// (repo@sha256:...). Floating tags are rejected. Defaults to the
	// reviewed pinned snapshot.
	// +optional
	dbRepository string,
) (*ScanResult, error) {
	if m.Container == nil {
		return nil, fmt.Errorf("image: scan requires a built container")
	}
	dbRepo := scan.TrivyDBRepository
	if dbRepository != "" {
		dbRepo = dbRepository
	}
	args, err := scan.BuildTrivyArgs(severity, timeout, dbRepo)
	if err != nil {
		return nil, err
	}

	// Export the actual built artifact; the scan never touches a registry.
	tarball := m.Container.AsTarball(dagger.ContainerAsTarballOpts{
		MediaTypes: dagger.ImageMediaTypesDockerMediaTypes,
	})

	scanCtr := dag.Container().
		From(scan.TrivyImage).
		WithoutEntrypoint().
		WithMountedFile(scan.InputPath, tarball).
		WithMountedCache(scan.CacheDir, dag.CacheVolume(scan.DBCacheKey(dbRepo))).
		WithExec(args, dagger.ContainerWithExecOpts{
			Expect:         dagger.ReturnTypeAny,
			RedirectStdout: scan.ReportPath,
			RedirectStderr: scan.StderrLogPath,
		})
	code, err := scanCtr.ExitCode(ctx)
	if err != nil {
		return nil, fmt.Errorf("image: trivy scan could not be evaluated")
	}
	raw, err := scanCtr.File(scan.ReportPath).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("image: trivy report is missing (exit code %d)", code)
	}
	normalized, findings, err := scan.NormalizeTrivyReport([]byte(raw), severity)
	if err != nil {
		return nil, err
	}
	if err := scan.ClassifyExit(code, findings); err != nil {
		return nil, err
	}
	// Delete the raw report and captured logs; only the normalized report
	// leaves the module. Fail closed if the raw artifacts cannot be destroyed.
	if _, err := scanCtr.WithExec([]string{"rm", "-f", scan.ReportPath, scan.StderrLogPath}).Sync(ctx); err != nil {
		return nil, fmt.Errorf("image: trivy raw report cleanup failed")
	}
	return &ScanResult{
		Report:   dag.Directory().WithNewFile("trivy-report.json", string(normalized)).File("trivy-report.json"),
		Findings: findings,
	}, nil
}
