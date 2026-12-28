// Package scan provides pure, Dagger-free helpers that build the gosec argv
// and normalize its JSON report. It deliberately imports no Dagger packages
// so it can be unit-tested without a Dagger engine session.
package scan

import (
	"fmt"
)

const (
	// MinTimeoutSeconds and MaxTimeoutSeconds bound the overall scan deadline.
	MinTimeoutSeconds = 1
	MaxTimeoutSeconds = 3600

	// GosecVersion is the exact reviewed gosec release. It is always installed
	// with GOTOOLCHAIN=local via `go install <pkg>@v2.30.0`; a preinstalled
	// binary is never trusted.
	//
	// Pin evidence (2026-12-24), from `go mod download -json
	// github.com/securego/gosec/v2@v2.30.0` against proxy.golang.org:
	//   Sum:      h1:67aF6LHa7SAL6QEc4es857GrXTT50gUqmrl0XPhtDx0=
	//   GoModSum: h1:qQn/kd9spDGy4yCVezLnzPkUuHPhm6jiIcBANad01Sw=
	//   Origin:   github.com/securego/gosec tag v2.30.0
	//             commit 5eb1d104ef85ff2c905c877eb600e8c1dee33a22
	//   GoVersion: 1.26.0 (the module requires Go >= 1.26; older toolchains
	//             fail the install, which surfaces as an operational error)
	GosecVersion = "v2.30.0"

	// GosecInstallPackage is the exact version-suffixed install target.
	GosecInstallPackage = "github.com/securego/gosec/v2/cmd/gosec@" + GosecVersion

	// Fixed paths inside the scan container. The source is re-mounted
	// read-only at SrcMountPath; reports, logs, and the installed binary live
	// outside it.
	SrcMountPath  = "/scan/src"
	ReportPath    = "/tmp/gosec-report.json"
	BinDir        = "/tmp/gosec-bin"
	StdoutLogPath = "/tmp/scan-stdout.log"
	StderrLogPath = "/tmp/scan-stderr.log"
)

// ValidateTimeout validates an overall scan deadline in seconds.
func ValidateTimeout(timeout int) error {
	if timeout < MinTimeoutSeconds || timeout > MaxTimeoutSeconds {
		return fmt.Errorf("scan: timeout must be between %d and %d seconds, got %d", MinTimeoutSeconds, MaxTimeoutSeconds, timeout)
	}
	return nil
}

// BuildInstallArgs returns the argv that installs the exact pinned gosec
// binary into GOBIN (set by the caller to BinDir).
func BuildInstallArgs() []string {
	return []string{"go", "install", GosecInstallPackage}
}

// BuildGosecArgs returns the argv for the gosec scan. gosec has no native
// overall timeout, so the argv is wrapped in coreutils timeout (present in the
// Debian-based golang base images) to enforce the overall deadline.
//
// -no-fail lets the report be inspected instead of failing on findings; because
// gosec can exit zero both on findings and on package-loader errors, findings
// and operational errors are distinguished by parsing the report
// (NormalizeGosecReport), never by the exit code alone.
func BuildGosecArgs(timeout int) ([]string, error) {
	if err := ValidateTimeout(timeout); err != nil {
		return nil, err
	}
	argv := []string{
		BinDir + "/gosec",
		"-fmt=json",
		"-out=" + ReportPath,
		"-no-fail",
		"-exclude-generated",
		"./...",
	}
	wrapped := []string{"timeout", "-k", "5", fmt.Sprintf("%d", timeout)}
	return append(wrapped, argv...), nil
}

// ClassifyExit validates the gosec exit code. With -no-fail, gosec exits zero
// on findings and on loader errors alike, so only non-zero codes are
// operational here (including timeout kills 124/137); loader errors are
// detected from the report by NormalizeGosecReport.
func ClassifyExit(code int) error {
	if code == 0 {
		return nil
	}
	if code == 124 || code == 137 {
		return fmt.Errorf("scan: gosec timed out (exit code %d)", code)
	}
	return fmt.Errorf("scan: gosec failed with exit code %d", code)
}
