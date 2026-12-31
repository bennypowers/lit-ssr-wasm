//go:build qjs_only

package main

import (
	"bytes"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// javyAvailable reports whether the Javy engine is compiled into this
// build. It drives the test-binary build flags in TestMain so that
// `go test -tags qjs_only` exercises the slim binary.
const javyAvailable = false

func TestStdinModeJavyEngineUnavailable(t *testing.T) {
	// The slim binary must reject --engine=javy with a clear error
	// pointing at the qjs_only build tag.
	cmd := exec.Command(binaryPath, "--engine=javy", "--skip-bundle", filepath.Join("..", "..", "testdata", "test-components.js"))
	cmd.Stdin = strings.NewReader("<test-card></test-card>\x00")
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	if err == nil {
		t.Fatalf("expected non-zero exit, stderr: %s", stderr.String())
	}
	if !strings.Contains(stderr.String(), "qjs_only") {
		t.Errorf("stderr should mention the qjs_only tag, got: %s", stderr.String())
	}
	if s := stdout.String(); s != "" {
		t.Errorf("expected no stdout output, got: %q", s)
	}
}
