package scan

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Sentinel operational errors. Their messages never echo report content:
// raw reports contain source excerpts (the code field) and loader error
// text, so parse failures are reported generically.
var (
	errMalformedReport = errors.New("scan: malformed gosec report (invalid JSON)")
	errLoaderErrors    = errors.New("scan: gosec reported Go package loader errors")
	errNormalizeReport = errors.New("scan: failed to encode normalized report")
)

// gosecReport mirrors only the allow-listed subset of a gosec JSON report.
// The code field (source excerpt), details, cwe, and nosec metadata of each
// issue are deliberately not decoded beyond what suppression filtering needs.
type gosecReport struct {
	GolangErrors map[string]json.RawMessage `json:"Golang errors"`
	Issues       []gosecIssue               `json:"Issues"`
}

type gosecIssue struct {
	RuleID       string          `json:"rule_id"`
	File         string          `json:"file"`
	Line         string          `json:"line"`
	Column       string          `json:"column"`
	Severity     string          `json:"severity"`
	Confidence   string          `json:"confidence"`
	Nosec        bool            `json:"nosec"`
	Suppressions json.RawMessage `json:"suppressions"`
}

// normalizedIssue is the allow-listed normalized shape.
type normalizedIssue struct {
	RuleID     string `json:"rule_id"`
	File       string `json:"file"`
	Line       string `json:"line"`
	Column     string `json:"column"`
	Severity   string `json:"severity"`
	Confidence string `json:"confidence"`
}

type normalizedReport struct {
	Scanner  string            `json:"scanner"`
	Findings []normalizedIssue `json:"findings"`
}

// suppressed reports whether an issue was suppressed via //nosec or a
// suppression comment; suppressed issues are excluded from both the findings
// determination and the normalized report.
func (i gosecIssue) suppressed() bool {
	if i.Nosec {
		return true
	}
	s := strings.TrimSpace(string(i.Suppressions))
	return len(s) > 0 && s != "null"
}

// NormalizeGosecReport parses a raw gosec JSON report and returns the
// normalized allow-listed report plus whether any unsuppressed findings are
// present. Any package-loader error ("Golang errors") is an operational
// failure, never a partial success; loader error text is never echoed because
// it can contain source paths and excerpts.
func NormalizeGosecReport(raw []byte) ([]byte, bool, error) {
	var rep gosecReport
	if err := json.Unmarshal(raw, &rep); err != nil {
		return nil, false, errMalformedReport
	}
	if len(rep.GolangErrors) > 0 {
		return nil, false, errLoaderErrors
	}
	out := make([]normalizedIssue, 0, len(rep.Issues))
	for _, issue := range rep.Issues {
		if issue.suppressed() {
			continue
		}
		out = append(out, normalizedIssue{
			RuleID:     issue.RuleID,
			File:       strings.TrimPrefix(issue.File, SrcMountPath+"/"),
			Line:       issue.Line,
			Column:     issue.Column,
			Severity:   issue.Severity,
			Confidence: issue.Confidence,
		})
	}
	normalized, err := json.Marshal(normalizedReport{Scanner: "gosec", Findings: out})
	if err != nil {
		return nil, false, fmt.Errorf("%w: %v", errNormalizeReport, err)
	}
	return normalized, len(out) > 0, nil
}

// CheckFindings converts a completed scan's Findings flag into a check result.
// The error deliberately carries no report content or scanner metadata.
func CheckFindings(findings bool) error {
	if findings {
		return errors.New("findings detected")
	}
	return nil
}
