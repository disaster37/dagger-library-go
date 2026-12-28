package main

import (
	"context"
	"fmt"

	"dagger/golang/internal/dagger"
	"dagger/golang/internal/scan"
)

// ScanResult is the outcome of a completed security scan.
//
// A non-nil error always means the scan did not complete (invalid input,
// unavailable pinned tool, timeout, scanner crash, loader errors, or a
// malformed/missing report). Findings are never reported as errors: callers
// must gate explicitly on the Findings field.
type ScanResult struct {
	// Report is the normalized, allow-listed JSON report. It is non-nil after
	// every completed scan, including clean scans. Source excerpts and scanner
	// metadata are never included.
	Report *dagger.File

	// Findings reports whether the completed scan found one or more issues.
	// This is not an infrastructure error.
	Findings bool
}

// Gosec scans the Go source with the exact pinned gosec release
// (github.com/securego/gosec/v2/cmd/gosec@v2.30.0, installed with
// GOTOOLCHAIN=local; a preinstalled binary is never trusted).
//
// The current source state is re-mounted read-only at a dedicated path, so
// the scanner can never mutate the module's working copy; GOFLAGS=-mod=readonly
// makes the package loader fail rather than update go.mod/go.sum. The overall
// deadline is enforced by a coreutils timeout wrapper (present in the
// Debian-based golang base images; custom bases without it fail
// operationally). gosec runs with -no-fail, so findings and package-loader
// errors are distinguished by parsing the report, never by the exit code.
//
// The returned report is normalized to rule_id/file/line/column/severity/
// confidence fields only; source excerpts (the code field), details, CWE
// data, and suppression metadata are always dropped, and suppressed issues
// are excluded.
func (g *Golang) Gosec(
	ctx context.Context,
	// Overall scan deadline in seconds; valid range 1..3600.
	// +optional
	// +default=600
	timeout int,
) (*ScanResult, error) {
	args, err := scan.BuildGosecArgs(timeout)
	if err != nil {
		return nil, err
	}

	// Export the current source state and re-mount it read-only at a dedicated
	// path for the scan.
	src := g.Container.Directory(goWorkDir)

	ctr := g.Container
	if g.Private != nil {
		ctr = g.enablePrivateModules()
	}
	ctr = ctr.
		WithEnvVariable("GOTOOLCHAIN", "local").
		WithEnvVariable("GOBIN", scan.BinDir).
		WithMountedDirectory(scan.SrcMountPath, src, dagger.ContainerWithMountedDirectoryOpts{ReadOnly: true}).
		WithWorkdir(scan.SrcMountPath)

	// Always install the exact pinned gosec; never probe-and-skip.
	installCtr := ctr.WithExec(scan.BuildInstallArgs(), dagger.ContainerWithExecOpts{
		Expect:         dagger.ReturnTypeAny,
		RedirectStdout: scan.StdoutLogPath,
		RedirectStderr: scan.StderrLogPath,
	})
	installCode, err := installCtr.ExitCode(ctx)
	if err != nil {
		return nil, fmt.Errorf("golang: gosec install could not be evaluated")
	}
	if installCode != 0 {
		return nil, fmt.Errorf("golang: failed to install pinned gosec %s (exit code %d); it requires a Go toolchain >= 1.26 with GOTOOLCHAIN=local", scan.GosecVersion, installCode)
	}

	scanCtr := installCtr.
		WithEnvVariable("GOFLAGS", "-mod=readonly").
		WithExec(args, dagger.ContainerWithExecOpts{
			Expect:         dagger.ReturnTypeAny,
			RedirectStdout: scan.StdoutLogPath,
			RedirectStderr: scan.StderrLogPath,
		})
	code, err := scanCtr.ExitCode(ctx)
	if err != nil {
		return nil, fmt.Errorf("golang: gosec scan could not be evaluated")
	}
	raw, err := scanCtr.File(scan.ReportPath).Contents(ctx)
	if err != nil {
		return nil, fmt.Errorf("golang: gosec report is missing (exit code %d)", code)
	}
	normalized, findings, err := scan.NormalizeGosecReport([]byte(raw))
	if err != nil {
		return nil, err
	}
	if err := scan.ClassifyExit(code); err != nil {
		return nil, err
	}
	// Delete the raw report and captured logs; only the normalized report
	// leaves the module. Fail closed if the raw artifacts cannot be destroyed.
	if _, err := scanCtr.WithExec([]string{"rm", "-f", scan.ReportPath, scan.StdoutLogPath, scan.StderrLogPath}).Sync(ctx); err != nil {
		return nil, fmt.Errorf("golang: gosec raw report cleanup failed")
	}
	return &ScanResult{
		Report:   dag.Directory().WithNewFile("gosec-report.json", string(normalized)).File("gosec-report.json"),
		Findings: findings,
	}, nil
}
