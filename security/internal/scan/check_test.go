package scan

import "testing"

func TestCheckFindings(t *testing.T) {
	if err := CheckFindings(false); err != nil {
		t.Fatalf("clean scan must pass the check: %v", err)
	}
	if err := CheckFindings(true); err == nil {
		t.Fatal("findings must fail the check")
	} else if err.Error() != "findings detected" {
		t.Fatalf("unexpected check error: %q", err.Error())
	}
}
