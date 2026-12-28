package main

import (
	"context"
	"fmt"

	"dagger/golang/internal/scan"
)

// defaultCheckTimeoutSeconds mirrors Gosec's +default=600 annotation.
// Direct Go calls do not apply Dagger defaults, so keep both values in sync.
const defaultCheckTimeoutSeconds = 600

// CheckGosec scans the workspace Go packages and fails when findings are
// present. It uses the default 600-second deadline. Operational errors are
// returned unchanged and never include report content.
//
// +check
func (g *Golang) CheckGosec(ctx context.Context) error {
	result, err := g.Gosec(ctx, defaultCheckTimeoutSeconds)
	if err != nil {
		return err
	}
	if result == nil {
		return fmt.Errorf("golang: gosec returned no result")
	}
	if err := scan.CheckFindings(result.Findings); err != nil {
		return fmt.Errorf("golang: gosec %w", err)
	}
	return nil
}
