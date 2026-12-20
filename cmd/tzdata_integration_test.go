package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestScalerTimezoneDataWithoutHostZoneinfo(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("requires a Linux scratch container")
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("docker is not available")
	}
	dockerVersion := exec.CommandContext(t.Context(), "docker", "version", "--format", "{{.Server.Version}}")
	if out, err := dockerVersion.CombinedOutput(); err != nil {
		t.Skipf("docker daemon is unavailable: %v\n%s", err, out)
	}

	binary := filepath.Join(t.TempDir(), "scaler.test")
	build := exec.CommandContext(t.Context(), "go", "test", "-c", "-o", binary, "./internal/domain/scaler")
	// Under go test, the enclosing test starts in cmd; build.Dir = ".." selects
	// the repository root for ./internal/domain/scaler.
	build.Dir = ".."
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+runtime.GOARCH)
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build scaler test binary: %v\n%s", err, out)
	}

	contextDir := t.TempDir()
	dockerfile := filepath.Join(contextDir, "Dockerfile")
	if err := os.WriteFile(dockerfile, []byte("FROM scratch\n"), 0o600); err != nil {
		t.Fatalf("write scratch Dockerfile: %v", err)
	}
	image := fmt.Sprintf("sreportal-tzdata-smoke:%d", os.Getpid())
	platform := "linux/" + runtime.GOARCH
	buildImage := exec.CommandContext(t.Context(), "docker", "build", "--platform", platform,
		"--tag", image, "--file", dockerfile, contextDir)
	if out, err := buildImage.CombinedOutput(); err != nil {
		t.Fatalf("build scratch image: %v\n%s", err, out)
	}
	t.Cleanup(func() {
		_ = exec.Command("docker", "rmi", "--force", image).Run()
	})

	run := exec.CommandContext(t.Context(), "docker", "run", "--rm", "--network", "none",
		"--platform", platform,
		"-v", binary+":/scaler.test:ro",
		"--entrypoint", "/scaler.test",
		image,
		"-test.run", "^(TestTimezoneConversion|TestUnknownTimezone)$",
		"-test.v",
	)
	out, err := run.CombinedOutput()
	if err != nil {
		t.Fatalf("run scaler timezone tests without host zoneinfo: %v\n%s", err, out)
	}
	for _, name := range []string{"TestTimezoneConversion", "TestUnknownTimezone"} {
		if !strings.Contains(string(out), "--- PASS: "+name+" (") {
			t.Fatalf("smoke test did not run %s successfully\n%s", name, out)
		}
	}
}
