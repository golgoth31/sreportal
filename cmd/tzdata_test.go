package main

import (
	"os/exec"
	"slices"
	"strings"
	"testing"
)

func TestControllerEmbedsIANATimezoneData(t *testing.T) {
	out, err := exec.CommandContext(t.Context(), "go", "list", "-deps", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v\n%s", err, out)
	}
	if !slices.Contains(strings.Fields(string(out)), "time/tzdata") {
		t.Fatal("controller deps must include time/tzdata (via internal/domain/scaler) " +
			"so IANA zones load without host zoneinfo")
	}
}
