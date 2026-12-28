package scan

import (
	"strings"
	"testing"
)

const canary = "CANARY-SECRET-9f8e7d6c5b4a"

func TestNormalizeTrivyReport_Clean(t *testing.T) {
	raw := `{
		"SchemaVersion": 2,
		"Results": [
			{"Target": "/tmp/scan-input.tar (alpine 3.18.12)", "Class": "os-pkgs", "Type": "alpine"}
		]
	}`
	normalized, findings, err := NormalizeTrivyReport([]byte(raw), "HIGH,CRITICAL")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if findings {
		t.Error("clean report must not report findings")
	}
	if !strings.Contains(string(normalized), `"findings":[]`) {
		t.Errorf("clean report must contain an empty findings array, got %s", normalized)
	}
}

func TestNormalizeTrivyReport_FindingsRedacted(t *testing.T) {
	raw := `{
		"SchemaVersion": 2,
		"ArtifactID": "sha256:` + canary + `",
		"Metadata": {"ImageID": "sha256:` + canary + `", "RepoTags": ["` + canary + `"]},
		"Results": [
			{
				"Target": "/tmp/scan-input.tar (alpine 3.16.0)",
				"Class": "os-pkgs",
				"Type": "alpine",
				"Vulnerabilities": [
					{
						"VulnerabilityID": "CVE-2022-30065",
						"PkgID": "` + canary + `",
						"PkgName": "busybox",
						"InstalledVersion": "1.35.0-r13",
						"FixedVersion": "1.35.0-r15",
						"Severity": "HIGH",
						"Title": "busybox: use-after-free in awk",
						"Description": "` + canary + `",
						"References": ["https://example.com/` + canary + `"],
						"Layer": {"Digest": "sha256:` + canary + `"},
						"SeveritySource": "` + canary + `"
					},
					{
						"VulnerabilityID": "CVE-2022-0001",
						"PkgName": "ssl_client",
						"InstalledVersion": "1.0",
						"FixedVersion": "1.1",
						"Severity": "LOW",
						"Title": "low severity issue filtered out"
					}
				]
			}
		]
	}`
	normalized, findings, err := NormalizeTrivyReport([]byte(raw), "HIGH,CRITICAL")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !findings {
		t.Error("expected findings")
	}
	out := string(normalized)
	for _, want := range []string{
		`"target":"(alpine 3.16.0)"`,
		`"vulnerability_id":"CVE-2022-30065"`,
		`"package":"busybox"`,
		`"installed_version":"1.35.0-r13"`,
		`"fixed_version":"1.35.0-r15"`,
		`"severity":"HIGH"`,
		`"title":"busybox: use-after-free in awk"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("normalized report missing %q: %s", want, out)
		}
	}
	if strings.Contains(out, "CVE-2022-0001") {
		t.Errorf("LOW severity vulnerability must be filtered out: %s", out)
	}
	if strings.Contains(out, canary) {
		t.Errorf("canary leaked into normalized report: %s", out)
	}
	for _, forbidden := range []string{"Description", "References", "Layer", "PkgID", "SeveritySource", "ArtifactID", "Metadata", "RepoTags", "ImageID", "Class", "SchemaVersion"} {
		if strings.Contains(out, `"`+forbidden+`"`) {
			t.Errorf("forbidden key %q present in normalized report: %s", forbidden, out)
		}
	}
}

func TestNormalizeTrivyReport_SeverityFilterReapplied(t *testing.T) {
	raw := `{
		"Results": [
			{
				"Target": "/tmp/scan-input.tar (alpine 3.16.0)",
				"Vulnerabilities": [
					{"VulnerabilityID": "CVE-1", "PkgName": "a", "InstalledVersion": "1", "FixedVersion": "2", "Severity": "MEDIUM", "Title": "t"},
					{"VulnerabilityID": "CVE-2", "PkgName": "b", "InstalledVersion": "1", "FixedVersion": "2", "Severity": "CRITICAL", "Title": "t"}
				]
			}
		]
	}`
	normalized, findings, err := NormalizeTrivyReport([]byte(raw), "CRITICAL")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !findings {
		t.Error("expected findings")
	}
	out := string(normalized)
	if strings.Contains(out, "CVE-1") || !strings.Contains(out, "CVE-2") {
		t.Errorf("severity filter not reapplied: %s", out)
	}
}

func TestNormalizeTrivyReport_Malformed(t *testing.T) {
	for _, raw := range []string{
		`not json ` + canary,
		`["not an object"]`,
		`{"Results": []} trailing`,
		``,
	} {
		_, _, err := NormalizeTrivyReport([]byte(raw), "HIGH")
		if err == nil {
			t.Errorf("expected error for raw %q", raw)
			continue
		}
		if strings.Contains(err.Error(), canary) {
			t.Errorf("canary leaked into error: %v", err)
		}
	}
	if _, _, err := NormalizeTrivyReport([]byte(`{"Results": []}`), "HIGH; rm -rf /"); err == nil {
		t.Error("expected severity validation error")
	}
}
