package scan

import (
	"strings"
	"testing"
)

func TestValidateTimeout(t *testing.T) {
	for _, tc := range []struct {
		in      int
		wantErr bool
	}{
		{0, true}, {-5, true}, {3601, true},
		{1, false}, {600, false}, {3600, false},
	} {
		err := ValidateTimeout(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("ValidateTimeout(%d) err=%v, wantErr=%v", tc.in, err, tc.wantErr)
		}
	}
}

func TestBuildInstallArgs(t *testing.T) {
	args := BuildInstallArgs()
	want := []string{"go", "install", "github.com/securego/gosec/v2/cmd/gosec@v2.30.0"}
	if strings.Join(args, " ") != strings.Join(want, " ") {
		t.Errorf("install argv = %v, want %v", args, want)
	}
	if !strings.HasSuffix(GosecInstallPackage, "@"+GosecVersion) {
		t.Errorf("install package %q must be pinned to @%s", GosecInstallPackage, GosecVersion)
	}
	for _, floating := range []string{"@latest", "@main", "@master"} {
		if strings.Contains(GosecInstallPackage, floating) {
			t.Errorf("install package %q uses floating ref %q", GosecInstallPackage, floating)
		}
	}
}

func TestBuildGosecArgs(t *testing.T) {
	args, err := BuildGosecArgs(600)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	joined := strings.Join(args, " ")
	if !strings.HasPrefix(joined, "timeout -k 5 600 /tmp/gosec-bin/gosec") {
		t.Errorf("argv missing timeout wrapper: %v", args)
	}
	for _, want := range []string{"-fmt=json", "-out=/tmp/gosec-report.json", "-no-fail", "-exclude-generated", "./..."} {
		if !strings.Contains(joined, want) {
			t.Errorf("argv %v missing %q", args, want)
		}
	}
	for _, a := range args {
		if strings.ContainsAny(a, ";&|`$()\n") {
			t.Errorf("argv element %q contains shell metacharacters", a)
		}
	}
	if _, err := BuildGosecArgs(0); err == nil {
		t.Error("expected timeout validation error")
	}
	if _, err := BuildGosecArgs(7200); err == nil {
		t.Error("expected timeout validation error")
	}
}

func TestClassifyExit(t *testing.T) {
	for _, tc := range []struct {
		code    int
		wantErr bool
	}{
		{0, false}, {1, true}, {2, true}, {124, true}, {137, true},
	} {
		err := ClassifyExit(tc.code)
		if (err != nil) != tc.wantErr {
			t.Errorf("ClassifyExit(%d) err=%v, wantErr=%v", tc.code, err, tc.wantErr)
		}
	}
}
