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
		{0, true}, {-1, true}, {3601, true},
		{1, false}, {600, false}, {3600, false},
	} {
		err := ValidateTimeout(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("ValidateTimeout(%d) err=%v, wantErr=%v", tc.in, err, tc.wantErr)
		}
	}
}

func TestValidateSeverity(t *testing.T) {
	for _, tc := range []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"HIGH,CRITICAL", "HIGH,CRITICAL", false},
		{"high,critical", "HIGH,CRITICAL", false},
		{" LOW , Medium ", "LOW,MEDIUM", false},
		{"HIGH,HIGH", "HIGH", false},
		{"CRITICAL", "CRITICAL", false},
		{"", "", true},
		{"HIGH,,CRITICAL", "", true},
		{"UNKNOWN", "", true},
		{"HIGH; rm -rf /", "", true},
		{"HIGH $(id)", "", true},
		{"HIGH\nCRITICAL", "", true},
		{"high,critical,unknown", "", true},
	} {
		got, err := ValidateSeverity(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("ValidateSeverity(%q) err=%v, wantErr=%v", tc.in, err, tc.wantErr)
			continue
		}
		if err == nil && got != tc.want {
			t.Errorf("ValidateSeverity(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestValidateDBRepository(t *testing.T) {
	valid := "ghcr.io/aquasecurity/trivy-db:2@sha256:76557f9b5a777611e527f3334203d4fd0957989ea83d0961db1b796cf62acecf"
	for _, tc := range []struct {
		in      string
		wantErr bool
	}{
		{valid, false},
		{"ghcr.io/aquasecurity/trivy-db@sha256:" + strings.Repeat("a", 64), false},
		{"ghcr.io/aquasecurity/trivy-db:2", true},      // floating tag, no digest
		{"ghcr.io/aquasecurity/trivy-db:latest", true}, // floating tag
		{"ghcr.io/aquasecurity/trivy-db", true},        // no ref at all
		{"ghcr.io/aquasecurity/trivy-db:2@sha256:short", true},
		{"ghcr.io/aquasecurity/trivy-db:2@sha256:" + strings.Repeat("g", 64), true}, // non-hex
		{"ghcr.io/aquasecurity/trivy-db:2@sha256:" + strings.Repeat("a", 65), true}, // too long
		{"", true},
		{"ghcr.io/x/y@sha256:" + strings.Repeat("a", 64) + "; rm -rf /", true},
		{"ghcr.io/x/y@sha256:" + strings.Repeat("a", 64) + "\n", true},
		{strings.Repeat("a", 600), true},
	} {
		_, err := ValidateDBRepository(tc.in)
		if (err != nil) != tc.wantErr {
			t.Errorf("ValidateDBRepository(%q) err=%v, wantErr=%v", tc.in, err, tc.wantErr)
		}
	}
	got, err := ValidateDBRepository(valid)
	if err != nil || got != valid {
		t.Errorf("ValidateDBRepository(valid) = %q, %v", got, err)
	}
}

func TestDBCacheKey(t *testing.T) {
	if got := DBCacheKey(TrivyDBRepository); got != TrivyDBCacheKey {
		t.Errorf("DBCacheKey(TrivyDBRepository) = %q, want %q", got, TrivyDBCacheKey)
	}
	other := "ghcr.io/aquasecurity/trivy-db:2@sha256:" + strings.Repeat("b", 64)
	if got := DBCacheKey(other); got == TrivyDBCacheKey || !strings.HasPrefix(got, "trivy-db-") {
		t.Errorf("DBCacheKey must derive a distinct key from the digest, got %q", got)
	}
}

func TestBuildTrivyArgs(t *testing.T) {
	args, err := BuildTrivyArgs("HIGH,CRITICAL", 600, TrivyDBRepository)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"trivy image",
		"--input /tmp/scan-input.tar",
		"--scanners vuln",
		"--db-repository " + TrivyDBRepository,
		"--cache-dir /root/.cache/trivy",
		"--format json",
		"--severity HIGH,CRITICAL",
		"--exit-code=10",
		"--timeout=600s",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("argv %v missing %q", args, want)
		}
	}
	for _, forbidden := range []string{"--scanners config", "--scanners secret", "fs", "--input -"} {
		if strings.Contains(joined, forbidden) {
			t.Errorf("argv %v must not contain %q", args, forbidden)
		}
	}
	for _, a := range args {
		if strings.ContainsAny(a, ";&|`$()\n") {
			t.Errorf("argv element %q contains shell metacharacters", a)
		}
	}
	if _, err := BuildTrivyArgs("HIGH; rm -rf /", 600, TrivyDBRepository); err == nil {
		t.Error("expected severity validation error")
	}
	if _, err := BuildTrivyArgs("HIGH", 0, TrivyDBRepository); err == nil {
		t.Error("expected timeout validation error")
	}
	if _, err := BuildTrivyArgs("HIGH", 600, "ghcr.io/aquasecurity/trivy-db:2"); err == nil {
		t.Error("expected db repository validation error for floating tag")
	}
}

func TestPinsAreImmutable(t *testing.T) {
	for name, ref := range map[string]string{
		"trivy image": TrivyImage,
		"trivy db":    TrivyDBRepository,
	} {
		if !strings.Contains(ref, "@sha256:") {
			t.Errorf("%s ref %q is not digest-pinned", name, ref)
		}
		for _, floating := range []string{":latest", ":main", ":stable", ":canary"} {
			if strings.Contains(ref, floating) {
				t.Errorf("%s ref %q uses floating tag %q", name, ref, floating)
			}
		}
	}
	if DBCacheKey(TrivyDBRepository) != TrivyDBCacheKey {
		t.Errorf("cache key %q must be derived from the pinned DB digest in %q", TrivyDBCacheKey, TrivyDBRepository)
	}
}

func TestClassifyExit(t *testing.T) {
	for _, tc := range []struct {
		code     int
		findings bool
		wantErr  bool
	}{
		{0, false, false},
		{0, true, false}, // report wins over exit code
		{10, true, false},
		{10, false, true}, // findings code without findings is a contract violation
		{1, false, true},  // e.g. DB download failure
		{124, false, true},
	} {
		err := ClassifyExit(tc.code, tc.findings)
		if (err != nil) != tc.wantErr {
			t.Errorf("ClassifyExit(%d, %v) err=%v, wantErr=%v", tc.code, tc.findings, err, tc.wantErr)
		}
	}
}
