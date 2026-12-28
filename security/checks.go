package main

import (
	"context"
	"fmt"

	"dagger/security/internal/scan"
)

// defaultCheckTimeoutSeconds mirrors Gitleaks' +default=600 annotation.
// Direct Go calls do not apply Dagger defaults, so keep both values in sync.
const defaultCheckTimeoutSeconds = 600

// CheckGitleaks runs a working-tree secret scan and fails when findings are
// present. It uses bundled rules and the default 600-second deadline.
// Operational errors are returned unchanged and never include report content.
//
// +check
func (m *Security) CheckGitleaks(ctx context.Context) error {
	result, err := m.Gitleaks(ctx, false, nil, defaultCheckTimeoutSeconds)
	if err != nil {
		return err
	}
	if result == nil {
		return fmt.Errorf("security: gitleaks returned no result")
	}
	if err := scan.CheckFindings(result.Findings); err != nil {
		return fmt.Errorf("security: gitleaks %w", err)
	}
	return nil
}
