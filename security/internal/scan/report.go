package scan

import (
	"encoding/json"
	"errors"
	"fmt"
)

// Sentinel operational errors. Their messages never echo report content:
// raw reports can contain secret material and source excerpts even when the
// scanner was run with redaction, so parse failures are reported generically.
var (
	errMalformedGitleaksReport = errors.New("scan: malformed gitleaks report (invalid JSON)")
	errMalformedSemgrepReport  = errors.New("scan: malformed semgrep report (invalid JSON)")
	errSemgrepReportedErrors   = errors.New("scan: semgrep reported scan errors in its report")
	errNormalizeReport         = errors.New("scan: failed to encode normalized report")
)

// gitleaksFinding mirrors only the allow-listed subset of a gitleaks JSON
// finding. Every other field emitted by gitleaks (Secret, Match, Description,
// SymlinkFile, Entropy, Author, Email, Date, Message, Tags, Fingerprint,
// Link, ...) is deliberately not decoded and therefore dropped.
type gitleaksFinding struct {
	RuleID      string `json:"RuleID"`
	File        string `json:"File"`
	StartLine   int    `json:"StartLine"`
	EndLine     int    `json:"EndLine"`
	StartColumn int    `json:"StartColumn"`
	EndColumn   int    `json:"EndColumn"`
	Commit      string `json:"Commit"`
}

// gitleaksNormalizedFinding is the allow-listed normalized shape.
type gitleaksNormalizedFinding struct {
	RuleID      string `json:"rule_id"`
	File        string `json:"file"`
	StartLine   int    `json:"start_line"`
	EndLine     int    `json:"end_line"`
	StartColumn int    `json:"start_column"`
	EndColumn   int    `json:"end_column"`
	Commit      string `json:"commit,omitempty"`
}

type gitleaksNormalizedReport struct {
	Scanner  string                      `json:"scanner"`
	Findings []gitleaksNormalizedFinding `json:"findings"`
}

// NormalizeGitleaksReport parses a raw gitleaks JSON report and returns the
// normalized allow-listed report plus whether any findings are present. A
// clean scan yields a non-nil report with an empty findings array.
func NormalizeGitleaksReport(raw []byte) ([]byte, bool, error) {
	var findings []gitleaksFinding
	if err := json.Unmarshal(raw, &findings); err != nil {
		return nil, false, errMalformedGitleaksReport
	}
	out := make([]gitleaksNormalizedFinding, 0, len(findings))
	for _, f := range findings {
		out = append(out, gitleaksNormalizedFinding{
			RuleID:      f.RuleID,
			File:        stripMountPrefix(f.File),
			StartLine:   f.StartLine,
			EndLine:     f.EndLine,
			StartColumn: f.StartColumn,
			EndColumn:   f.EndColumn,
			Commit:      f.Commit,
		})
	}
	normalized, err := json.Marshal(gitleaksNormalizedReport{Scanner: "gitleaks", Findings: out})
	if err != nil {
		return nil, false, fmt.Errorf("%w: %v", errNormalizeReport, err)
	}
	return normalized, len(out) > 0, nil
}

// semgrepReport mirrors only the allow-listed subset of a semgrep JSON
// report. The extra object (message, metadata, severity, fingerprint, lines,
// validation_state, ...) is deliberately not decoded: extra.lines contains
// source excerpts and must never reach a normalized report.
type semgrepReport struct {
	Results []struct {
		CheckID string `json:"check_id"`
		Path    string `json:"path"`
		Start   struct {
			Line int `json:"line"`
			Col  int `json:"col"`
		} `json:"start"`
		End struct {
			Line int `json:"line"`
			Col  int `json:"col"`
		} `json:"end"`
	} `json:"results"`
	Errors []json.RawMessage `json:"errors"`
}

type semgrepNormalizedFinding struct {
	CheckID     string `json:"check_id"`
	Path        string `json:"path"`
	StartLine   int    `json:"start_line"`
	StartColumn int    `json:"start_column"`
	EndLine     int    `json:"end_line"`
	EndColumn   int    `json:"end_column"`
}

type semgrepNormalizedReport struct {
	Scanner  string                     `json:"scanner"`
	Findings []semgrepNormalizedFinding `json:"findings"`
}

// NormalizeSemgrepReport parses a raw semgrep JSON report and returns the
// normalized allow-listed report plus whether any findings are present.
// A non-empty errors array is an operational failure, never a partial success;
// error entries are never echoed because they can contain source excerpts.
func NormalizeSemgrepReport(raw []byte) ([]byte, bool, error) {
	var rep semgrepReport
	if err := json.Unmarshal(raw, &rep); err != nil {
		return nil, false, errMalformedSemgrepReport
	}
	if len(rep.Errors) > 0 {
		return nil, false, errSemgrepReportedErrors
	}
	out := make([]semgrepNormalizedFinding, 0, len(rep.Results))
	for _, r := range rep.Results {
		out = append(out, semgrepNormalizedFinding{
			CheckID:     r.CheckID,
			Path:        stripMountPrefix(r.Path),
			StartLine:   r.Start.Line,
			StartColumn: r.Start.Col,
			EndLine:     r.End.Line,
			EndColumn:   r.End.Col,
		})
	}
	normalized, err := json.Marshal(semgrepNormalizedReport{Scanner: "semgrep", Findings: out})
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
