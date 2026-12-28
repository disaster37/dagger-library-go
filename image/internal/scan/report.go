package scan

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// Sentinel operational errors. Their messages never echo report content:
// raw reports contain package metadata, layer digests, and vulnerability
// descriptions, so parse failures are reported generically.
var (
	errMalformedReport = errors.New("scan: malformed trivy report (invalid JSON)")
	errNormalizeReport = errors.New("scan: failed to encode normalized report")
)

// trivyReport mirrors only the allow-listed subset of a trivy JSON report.
// Image config, environment, history, repo tags/digests, layer diff IDs,
// package identifiers, references, CVSS data, and dates are deliberately not
// decoded and therefore dropped.
type trivyReport struct {
	Results []struct {
		Target          string `json:"Target"`
		Vulnerabilities []struct {
			VulnerabilityID  string `json:"VulnerabilityID"`
			PkgName          string `json:"PkgName"`
			InstalledVersion string `json:"InstalledVersion"`
			FixedVersion     string `json:"FixedVersion"`
			Severity         string `json:"Severity"`
			Title            string `json:"Title"`
		} `json:"Vulnerabilities"`
	} `json:"Results"`
}

// normalizedVulnerability is the allow-listed normalized shape.
type normalizedVulnerability struct {
	Target           string `json:"target"`
	VulnerabilityID  string `json:"vulnerability_id"`
	Package          string `json:"package"`
	InstalledVersion string `json:"installed_version"`
	FixedVersion     string `json:"fixed_version"`
	Severity         string `json:"severity"`
	Title            string `json:"title"`
}

type normalizedReport struct {
	Scanner  string                    `json:"scanner"`
	Findings []normalizedVulnerability `json:"findings"`
}

// NormalizeTrivyReport parses a raw trivy JSON report and returns the
// normalized allow-listed report plus whether any vulnerabilities matching
// the requested severities are present. The severity filter is re-applied
// here as defense in depth even though trivy already filtered via
// --severity. The fixed input-tarball path is stripped from targets.
func NormalizeTrivyReport(raw []byte, severity string) ([]byte, bool, error) {
	sev, err := ValidateSeverity(severity)
	if err != nil {
		return nil, false, err
	}
	allowed := make(map[string]bool)
	for _, s := range strings.Split(sev, ",") {
		allowed[s] = true
	}

	var rep trivyReport
	if err := json.Unmarshal(raw, &rep); err != nil {
		return nil, false, errMalformedReport
	}
	out := make([]normalizedVulnerability, 0)
	for _, result := range rep.Results {
		target := strings.TrimSpace(strings.TrimPrefix(result.Target, InputPath))
		for _, v := range result.Vulnerabilities {
			if !allowed[strings.ToUpper(v.Severity)] {
				continue
			}
			out = append(out, normalizedVulnerability{
				Target:           target,
				VulnerabilityID:  v.VulnerabilityID,
				Package:          v.PkgName,
				InstalledVersion: v.InstalledVersion,
				FixedVersion:     v.FixedVersion,
				Severity:         v.Severity,
				Title:            v.Title,
			})
		}
	}
	normalized, err := json.Marshal(normalizedReport{Scanner: "trivy", Findings: out})
	if err != nil {
		return nil, false, fmt.Errorf("%w: %v", errNormalizeReport, err)
	}
	return normalized, len(out) > 0, nil
}
