package main

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

// TestControllerEmbedsIANATimezoneData checks the production dependency graph,
// not runtime timezone loading. Under go test, the working directory is cmd.
func TestControllerEmbedsIANATimezoneData(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v\n%s", err, out)
	}
	if !slices.Contains(strings.Fields(string(out)), "time/tzdata") {
		t.Fatal("controller dependency graph must include time/tzdata " +
			"so IANA zones can load without host zoneinfo")
	}
}
