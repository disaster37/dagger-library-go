package scan

import (
	"strings"
	"testing"
)

const canary = "CANARY-SECRET-9f8e7d6c5b4a"

func TestValidateTimeout(t *testing.T) {
	for _, tc := range []struct {
		in      int
		wantErr bool
	}{
		{0, true}, {-1, true}, {3601, true}, {999999, true},
		{1, false}, {600, false}, {3600, false},
	} {
		err := ValidateTimeout(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("ValidateTimeout(%d) err=%v, wantErr=%v", tc.in, err, tc.wantErr)
		}
	}
}

func TestBuildGitleaksArgs(t *testing.T) {
	args, err := BuildGitleaksArgs(false, "", 600, ReportPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := []string{
		"/usr/bin/gitleaks", "dir", "/src",
		"--no-banner", "--no-color", "--redact=100",
		"--report-format=json", "--report-path=/tmp/scan-report.json",
		"--exit-code=10", "--timeout=600",
	}
	if strings.Join(args, " ") != strings.Join(want, " ") {
		t.Errorf("dir argv = %v, want %v", args, want)
	}

	args, err = BuildGitleaksArgs(true, GitleaksConfigPath, 60, ReportPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{"git /src", "--config=/tmp/gitleaks-config.toml", "--timeout=60", "--exit-code=10", "--redact=100"} {
		if !strings.Contains(joined, want) {
			t.Errorf("git argv %v missing %q", args, want)
		}
	}

	if _, err := BuildGitleaksArgs(false, "", 0, ReportPath); err == nil {
		t.Error("expected timeout validation error")
	}
	if _, err := BuildGitleaksArgs(false, "", 3601, ReportPath); err == nil {
		t.Error("expected timeout validation error")
	}
}

func TestBuildGitleaksArgs_NoCallerStringsInArgv(t *testing.T) {
	// The only caller inputs are a bool and a validated int; no caller-controlled
	// string can reach argv, so injection-shaped input is impossible by
	// construction. Guard the fixed shape anyway.
	args, err := BuildGitleaksArgs(true, GitleaksConfigPath, 600, ReportPath)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, a := range args {
		if strings.ContainsAny(a, ";&|`$()\n") {
			t.Errorf("argv element %q contains shell metacharacters", a)
		}
	}
}

func TestBuildSemgrepArgs(t *testing.T) {
	args, err := BuildSemgrepArgs(SemgrepRulesPath, ReportPath, 600)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	joined := strings.Join(args, " ")
	// Overall deadline enforced by coreutils timeout wrapper.
	if !strings.HasPrefix(joined, "timeout -k 5 600 semgrep scan") {
		t.Errorf("argv missing timeout wrapper: %v", args)
	}
	for _, want := range []string{"--config=/tmp/semgrep-rules.yaml", "--json", "--json-output=/tmp/scan-report.json", "--metrics=off", "--timeout=600", "/src"} {
		if !strings.Contains(joined, want) {
			t.Errorf("argv %v missing %q", args, want)
		}
	}
	for _, forbidden := range []string{"--error", "p/default", "auto", "registry"} {
		if strings.Contains(joined, forbidden) {
			t.Errorf("argv %v must not contain %q", args, forbidden)
		}
	}
	if _, err := BuildSemgrepArgs(SemgrepRulesPath, ReportPath, 0); err == nil {
		t.Error("expected timeout validation error")
	}
}

func TestClassifyExit(t *testing.T) {
	for _, tc := range []struct {
		name         string
		code         int
		findingsCode int
		findings     bool
		wantErr      bool
	}{
		{"clean", 0, 10, false, false},
		{"clean exit with findings in report (report wins)", 0, 10, true, false},
		{"findings code with findings", 10, 10, true, false},
		{"findings code without findings is a contract violation", 10, 10, false, true},
		{"operational error", 1, 10, false, true},
		{"operational error on findings code scanner", 2, 10, true, true},
		{"timeout kill", 124, 10, false, true},
		{"timeout kill after grace", 137, 10, false, true},
		{"semgrep clean", 0, 0, false, false},
		{"semgrep findings exit zero", 0, 0, true, false},
		{"semgrep operational", 7, 0, false, true},
		{"semgrep timeout", 124, 0, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := ClassifyExit("scanner", tc.code, tc.findingsCode, tc.findings)
			if (err != nil) != tc.wantErr {
				t.Errorf("ClassifyExit(code=%d, findingsCode=%d, findings=%v) err=%v, wantErr=%v",
					tc.code, tc.findingsCode, tc.findings, err, tc.wantErr)
			}
		})
	}
}

func TestPinsAreImmutable(t *testing.T) {
	for name, ref := range map[string]string{
		"gitleaks": GitleaksImage,
		"semgrep":  SemgrepImage,
	} {
		if !strings.Contains(ref, "@sha256:") {
			t.Errorf("%s image ref %q is not digest-pinned", name, ref)
		}
		for _, floating := range []string{":latest", ":main", ":stable", ":canary"} {
			if strings.Contains(ref, floating) {
				t.Errorf("%s image ref %q uses floating tag %q", name, ref, floating)
			}
		}
	}
}
