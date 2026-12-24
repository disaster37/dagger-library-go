package main

import (
	"context"
	"fmt"

	"dagger/security/internal/dagger"
	"dagger/security/internal/scan"
)

// Gitleaks scans the source for secrets with the exact digest-pinned gitleaks
// release. The working tree is scanned by default; history=true scans the
// local Git history and requires the source to contain .git (nothing is
// fetched or cloned implicitly).
//
// The source is mounted read-only and gitleaks runs as a non-root user with
// --redact=100. The returned report is normalized to rule/file/location (and
// optional commit) fields only: secret values, match excerpts, author
// metadata, and fingerprints are always dropped, because --redact alone does
// not cover every report field.
func (m *Security) Gitleaks(
	ctx context.Context,
	// Scan local Git history instead of only the working tree.
	// +optional
	history bool,
	// Optional reviewed Gitleaks config; nil uses the rules bundled with the
	// pinned binary.
	// +optional
	config *dagger.File,
	// Overall scan deadline in seconds; valid range 1..3600.
	// +optional
	// +default=600
	timeout int,
) (*ScanResult, error) {
	if m.Src == nil {
		return nil, fmt.Errorf("security: gitleaks requires a source directory")
	}
	configPath := ""
	if config != nil {
		configPath = scan.GitleaksConfigPath
	}
	args, err := scan.BuildGitleaksArgs(history, configPath, timeout, scan.ReportPath)
	if err != nil {
		return nil, err
	}
	if history {
		if _, err := m.Src.Directory(".git").Sync(ctx); err != nil {
			return nil, fmt.Errorf("security: gitleaks history scan requires a source directory containing .git")
		}
	}

	ctr := dag.Container().
		From(scan.GitleaksImage).
		WithoutEntrypoint().
		WithUser("65532:65532").
		WithMountedDirectory(scan.SrcMountPath, m.Src, dagger.ContainerWithMountedDirectoryOpts{ReadOnly: true})
	if config != nil {
		ctr = ctr.WithMountedFile(scan.GitleaksConfigPath, config, dagger.ContainerWithMountedFileOpts{Owner: "65532:65532"})
	}

	code, raw, scanCtr, err := runScan(ctx, ctr, args, "gitleaks")
	if err != nil {
		return nil, err
	}
	return finishScan(ctx, scanCtr, code, raw, "gitleaks", scan.GitleaksFindingsExitCode, scan.NormalizeGitleaksReport, "gitleaks-report.json")
}

// Semgrep scans the source with the exact digest-pinned semgrep release and a
// caller-supplied, reviewed rules file. No registry default ruleset (auto,
// p/default) and no API token are ever used; metrics are disabled both via
// --metrics=off and SEMGREP_SEND_METRICS=off.
//
// The source is mounted read-only and semgrep runs as the image's non-root
// user. The returned report is normalized to check_id/path/location fields
// only: messages, source lines, metavars, and metadata are always dropped.
// Semgrep exits zero on findings in this mode, so findings are determined by
// parsing the report; a non-empty errors array is an operational failure.
func (m *Security) Semgrep(
	ctx context.Context,
	// Reviewed Semgrep YAML rules. Required; no floating registry default.
	// +required
	config *dagger.File,
	// Overall scan deadline in seconds; valid range 1..3600.
	// +optional
	// +default=600
	timeout int,
) (*ScanResult, error) {
	if m.Src == nil {
		return nil, fmt.Errorf("security: semgrep requires a source directory")
	}
	if config == nil {
		return nil, fmt.Errorf("security: semgrep requires a reviewed rules file (config); registry defaults are not used")
	}
	args, err := scan.BuildSemgrepArgs(scan.SemgrepRulesPath, scan.ReportPath, timeout)
	if err != nil {
		return nil, err
	}

	ctr := dag.Container().
		From(scan.SemgrepImage).
		WithoutEntrypoint().
		WithEnvVariable("SEMGREP_SEND_METRICS", "off").
		// The pinned image's default user needs a writable HOME; the source
		// mount stays read-only and /tmp is the only writable scratch space.
		WithEnvVariable("HOME", "/tmp").
		WithMountedDirectory(scan.SrcMountPath, m.Src, dagger.ContainerWithMountedDirectoryOpts{ReadOnly: true}).
		WithMountedFile(scan.SemgrepRulesPath, config, dagger.ContainerWithMountedFileOpts{Owner: "1000:1000"})

	code, raw, scanCtr, err := runScan(ctx, ctr, args, "semgrep")
	if err != nil {
		return nil, err
	}
	return finishScan(ctx, scanCtr, code, raw, "semgrep", 0, scan.NormalizeSemgrepReport, "semgrep-report.json")
}

// finishScan normalizes the raw report, classifies the exit code, destroys
// raw artifacts, and builds the result. Findings always come from the
// normalized report, never from the exit code alone.
func finishScan(
	ctx context.Context,
	scanCtr *dagger.Container,
	code int,
	raw []byte,
	scanner string,
	findingsCode int,
	normalize func([]byte) ([]byte, bool, error),
	reportName string,
) (*ScanResult, error) {
	normalized, findings, err := normalize(raw)
	if err != nil {
		return nil, err
	}
	if err := scan.ClassifyExit(scanner, code, findingsCode, findings); err != nil {
		return nil, err
	}
	if err := cleanupScan(ctx, scanCtr); err != nil {
		return nil, fmt.Errorf("security: %s %w", scanner, err)
	}
	return &ScanResult{
		Report:   dag.Directory().WithNewFile(reportName, string(normalized)).File(reportName),
		Findings: findings,
	}, nil
}

// runScan executes argv with any exit code accepted, captures the exit code,
// and reads the raw report. It returns the post-exec container so callers can
// clean up raw artifacts from the correct state. Scanner stdout/stderr are
// redirected to files outside the source mount and never returned, so raw
// scanner output (which can contain secret material) cannot leak through logs
// or errors.
func runScan(ctx context.Context, ctr *dagger.Container, args []string, scanner string) (int, []byte, *dagger.Container, error) {
	ctr = ctr.WithExec(args, dagger.ContainerWithExecOpts{
		Expect:         dagger.ReturnTypeAny,
		RedirectStdout: scan.StdoutLogPath,
		RedirectStderr: scan.StderrLogPath,
	})
	code, err := ctr.ExitCode(ctx)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("security: %s scan could not be evaluated", scanner)
	}
	raw, err := ctr.File(scan.ReportPath).Contents(ctx)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("security: %s report is missing (exit code %d)", scanner, code)
	}
	return code, []byte(raw), ctr, nil
}

// cleanupScan deletes the raw report and the captured logs from the scan
// container. Only the normalized report ever leaves the module; a scan whose
// raw artifacts cannot be destroyed is failed closed rather than returned.
func cleanupScan(ctx context.Context, ctr *dagger.Container) error {
	_, err := ctr.WithExec([]string{"rm", "-f", scan.ReportPath, scan.StdoutLogPath, scan.StderrLogPath}).Sync(ctx)
	if err != nil {
		return fmt.Errorf("raw report cleanup failed")
	}
	return nil
}
