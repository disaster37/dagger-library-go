package main

import (
	"context"
)

// CheckBuild compiles the project and fails when the build fails.
//
// +check
func (g *Golang) CheckBuild(ctx context.Context) error {
	_, err := g.Build("", "", "", "", []string{"-s", "-w"}).Sync(ctx)
	return err
}

// CheckLint lints the project using golangci-lint and fails when issues are found.
//
// +check
func (g *Golang) CheckLint(ctx context.Context) error {
	_, err := g.Lint(ctx)
	return err
}

// CheckTest runs the project's Go tests and fails when any test fails.
//
// +check
func (g *Golang) CheckTest(ctx context.Context) error {
	_, err := g.Test(ctx, false, false, "", "", false, "").Sync(ctx)
	return err
}

// CheckVulncheck scans the project for known vulnerabilities using govulncheck
// and fails when vulnerabilities are reported.
//
// +check
func (g *Golang) CheckVulncheck(ctx context.Context) error {
	_, err := g.Vulncheck(ctx)
	return err
}
