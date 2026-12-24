package scan

import (
	"strings"
	"testing"
)

const canary = "CANARY-SECRET-9f8e7d6c5b4a"

func TestNormalizeGosecReport_Clean(t *testing.T) {
	raw := `{"Golang errors": {}, "Issues": [], "Stats": {"files": 1}}`
	normalized, findings, err := NormalizeGosecReport([]byte(raw))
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

func TestNormalizeGosecReport_FindingsRedacted(t *testing.T) {
	raw := `{
		"Golang errors": {},
		"Issues": [
			{
				"severity": "MEDIUM",
				"confidence": "HIGH",
				"cwe": {"id": "328", "url": "https://example.com/` + canary + `"},
				"rule_id": "G401",
				"details": "` + canary + `",
				"file": "/scan/src/main.go",
				"code": "5: func main() {\n6: \t_ = \"` + canary + `\"\n",
				"line": "6",
				"column": "7",
				"nosec": false,
				"suppressions": null
			}
		]
	}`
	normalized, findings, err := NormalizeGosecReport([]byte(raw))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !findings {
		t.Error("expected findings")
	}
	out := string(normalized)
	for _, want := range []string{`"rule_id":"G401"`, `"file":"main.go"`, `"line":"6"`, `"column":"7"`, `"severity":"MEDIUM"`, `"confidence":"HIGH"`} {
		if !strings.Contains(out, want) {
			t.Errorf("normalized report missing %q: %s", want, out)
		}
	}
	if strings.Contains(out, canary) {
		t.Errorf("canary leaked into normalized report: %s", out)
	}
	for _, forbidden := range []string{"code", "details", "cwe", "nosec", "suppressions"} {
		if strings.Contains(out, `"`+forbidden+`"`) {
			t.Errorf("forbidden key %q present in normalized report: %s", forbidden, out)
		}
	}
}

func TestNormalizeGosecReport_SuppressedExcluded(t *testing.T) {
	raw := `{
		"Golang errors": {},
		"Issues": [
			{"rule_id": "G101", "file": "/scan/src/a.go", "line": "1", "column": "1", "severity": "HIGH", "confidence": "HIGH", "nosec": true, "suppressions": null},
			{"rule_id": "G102", "file": "/scan/src/b.go", "line": "2", "column": "2", "severity": "HIGH", "confidence": "HIGH", "nosec": false, "suppressions": [{"line": "2", "justification": "` + canary + `"}]},
			{"rule_id": "G103", "file": "/scan/src/c.go", "line": "3", "column": "3", "severity": "LOW", "confidence": "HIGH", "nosec": false, "suppressions": null}
		]
	}`
	normalized, findings, err := NormalizeGosecReport([]byte(raw))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !findings {
		t.Error("expected findings from the unsuppressed issue")
	}
	out := string(normalized)
	if strings.Contains(out, "G101") || strings.Contains(out, "G102") {
		t.Errorf("suppressed issues must be excluded: %s", out)
	}
	if !strings.Contains(out, "G103") {
		t.Errorf("unsuppressed issue missing: %s", out)
	}
	if strings.Contains(out, canary) {
		t.Errorf("canary leaked into normalized report: %s", out)
	}
}

func TestNormalizeGosecReport_AllSuppressedIsClean(t *testing.T) {
	raw := `{
		"Golang errors": {},
		"Issues": [
			{"rule_id": "G101", "file": "/scan/src/a.go", "line": "1", "column": "1", "severity": "HIGH", "confidence": "HIGH", "nosec": true, "suppressions": null}
		]
	}`
	normalized, findings, err := NormalizeGosecReport([]byte(raw))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if findings {
		t.Error("fully suppressed report must not report findings")
	}
	if !strings.Contains(string(normalized), `"findings":[]`) {
		t.Errorf("expected empty findings array, got %s", normalized)
	}
}

func TestNormalizeGosecReport_LoaderErrorsAreOperational(t *testing.T) {
	raw := `{
		"Golang errors": {"/scan/src/bad.go": [{"line": 3, "column": 14, "error": "syntax error near ` + canary + `"}]},
		"Issues": []
	}`
	_, _, err := NormalizeGosecReport([]byte(raw))
	if err == nil {
		t.Fatal("expected operational error for loader errors")
	}
	if strings.Contains(err.Error(), canary) {
		t.Errorf("canary leaked into error: %v", err)
	}
}

func TestNormalizeGosecReport_Malformed(t *testing.T) {
	for _, raw := range []string{
		`not json ` + canary,
		`["not an object"]`,
		`{"Golang errors": {}, "Issues": []} trailing`,
		``,
	} {
		_, _, err := NormalizeGosecReport([]byte(raw))
		if err == nil {
			t.Errorf("expected error for raw %q", raw)
			continue
		}
		if strings.Contains(err.Error(), canary) {
			t.Errorf("canary leaked into error: %v", err)
		}
	}
}
