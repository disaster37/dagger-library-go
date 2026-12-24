package scan

import (
	"strings"
	"testing"
)

func TestNormalizeGitleaksReport_Clean(t *testing.T) {
	normalized, findings, err := NormalizeGitleaksReport([]byte(`[]`))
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

func TestNormalizeGitleaksReport_FindingsRedacted(t *testing.T) {
	raw := `[
		{
			"RuleID": "generic-api-key",
			"Description": "` + canary + ` description",
			"StartLine": 1,
			"EndLine": 1,
			"StartColumn": 1,
			"EndColumn": 52,
			"Match": "api_key = \"` + canary + `\"",
			"Secret": "` + canary + `",
			"File": "/src/leak.yaml",
			"SymlinkFile": "",
			"Commit": "abc123",
			"Entropy": 3.63,
			"Author": "` + canary + `",
			"Email": "` + canary + `@example.com",
			"Date": "2026-01-01",
			"Message": "` + canary + `",
			"Tags": ["` + canary + `"],
			"Fingerprint": "/src/leak.yaml:generic-api-key:1"
		}
	]`
	normalized, findings, err := NormalizeGitleaksReport([]byte(raw))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !findings {
		t.Error("expected findings")
	}
	out := string(normalized)
	for _, want := range []string{`"rule_id":"generic-api-key"`, `"file":"leak.yaml"`, `"start_line":1`, `"end_column":52`, `"commit":"abc123"`} {
		if !strings.Contains(out, want) {
			t.Errorf("normalized report missing %q: %s", want, out)
		}
	}
	if strings.Contains(out, canary) {
		t.Errorf("canary leaked into normalized report: %s", out)
	}
	for _, forbidden := range []string{"Secret", "Match", "Description", "Author", "Email", "Fingerprint", "Entropy", "Message", "Tags", "SymlinkFile"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("forbidden key %q present in normalized report: %s", forbidden, out)
		}
	}
}

func TestNormalizeGitleaksReport_Malformed(t *testing.T) {
	for _, raw := range []string{
		`not json at all ` + canary,
		`{"RuleID": "x"}`, // wrong shape: object instead of array
		`[{"RuleID": "x"}] trailing garbage`,
		``,
	} {
		_, _, err := NormalizeGitleaksReport([]byte(raw))
		if err == nil {
			t.Errorf("expected error for raw %q", raw)
			continue
		}
		if strings.Contains(err.Error(), canary) {
			t.Errorf("canary leaked into error: %v", err)
		}
	}
}

func TestNormalizeSemgrepReport_Clean(t *testing.T) {
	raw := `{"version":"1.190.0","results":[],"errors":[],"paths":{"scanned":["/src/app.py"]}}`
	normalized, findings, err := NormalizeSemgrepReport([]byte(raw))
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

func TestNormalizeSemgrepReport_FindingsRedacted(t *testing.T) {
	raw := `{
		"version": "1.190.0",
		"results": [
			{
				"check_id": "canary-rule",
				"path": "/src/app.py",
				"start": {"line": 2, "col": 4, "offset": 9},
				"end": {"line": 2, "col": 10, "offset": 15},
				"extra": {
					"message": "` + canary + `",
					"metadata": {"canary": "` + canary + `"},
					"severity": "WARNING",
					"fingerprint": "` + canary + `",
					"lines": "if x == x:  # ` + canary + `",
					"validation_state": "NO_VALIDATOR"
				}
			}
		],
		"errors": []
	}`
	normalized, findings, err := NormalizeSemgrepReport([]byte(raw))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !findings {
		t.Error("expected findings")
	}
	out := string(normalized)
	for _, want := range []string{`"check_id":"canary-rule"`, `"path":"app.py"`, `"start_line":2`, `"start_column":4`, `"end_line":2`, `"end_column":10`} {
		if !strings.Contains(out, want) {
			t.Errorf("normalized report missing %q: %s", want, out)
		}
	}
	if strings.Contains(out, canary) {
		t.Errorf("canary leaked into normalized report: %s", out)
	}
	for _, forbidden := range []string{"extra", "message", "metadata", "fingerprint", "lines", "severity", "offset"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("forbidden key %q present in normalized report: %s", forbidden, out)
		}
	}
}

func TestNormalizeSemgrepReport_ErrorsAreOperational(t *testing.T) {
	raw := `{
		"results": [],
		"errors": [{"code": 7, "level": "error", "message": "` + canary + `", "path": "/src/app.py"}]
	}`
	_, _, err := NormalizeSemgrepReport([]byte(raw))
	if err == nil {
		t.Fatal("expected operational error for non-empty errors array")
	}
	if strings.Contains(err.Error(), canary) {
		t.Errorf("canary leaked into error: %v", err)
	}
}

func TestNormalizeSemgrepReport_Malformed(t *testing.T) {
	for _, raw := range []string{
		`not json ` + canary,
		`["not an object"]`,
		``,
	} {
		_, _, err := NormalizeSemgrepReport([]byte(raw))
		if err == nil {
			t.Errorf("expected error for raw %q", raw)
			continue
		}
		if strings.Contains(err.Error(), canary) {
			t.Errorf("canary leaked into error: %v", err)
		}
	}
}
