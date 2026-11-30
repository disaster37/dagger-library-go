package main

import (
	"context"
)

// CheckLint lints the Helm chart (helm dependency update + helm lint .) and
// fails when issues are found.
//
// +check
func (m *Helm) CheckLint(ctx context.Context) error {
	_, err := m.Lint(ctx)
	return err
}
