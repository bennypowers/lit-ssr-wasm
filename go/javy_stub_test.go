//go:build qjs_only

package litssr

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// requireJavy skips Javy-dependent tests in the qjs_only build, where the
// Javy engine and bytecode API are compile-time stubs.
func requireJavy(tb testing.TB) {
	tb.Skip("Javy engine not built (qjs_only build tag)")
}

func TestJavyUnavailableErrors(t *testing.T) {
	ctx := context.Background()

	_, err := NewWithEngine(ctx, testSource, 1, EngineJavy)
	if !errors.Is(err, errJavyUnavailable) {
		t.Errorf("NewWithEngine(EngineJavy): got %v, want errJavyUnavailable", err)
	}
	if err == nil || !strings.Contains(err.Error(), "qjs_only") {
		t.Errorf("error should mention the qjs_only tag, got: %v", err)
	}

	_, err = CompileSource(ctx, testSource)
	if !errors.Is(err, errJavyUnavailable) {
		t.Errorf("CompileSource: got %v, want errJavyUnavailable", err)
	}

	_, err = CompileFiles(ctx, []string{"testdata/test-components.ts"})
	if !errors.Is(err, errJavyUnavailable) {
		t.Errorf("CompileFiles: got %v, want errJavyUnavailable", err)
	}

	_, err = NewFromBytecode(ctx, []byte{0}, 1)
	if !errors.Is(err, errJavyUnavailable) {
		t.Errorf("NewFromBytecode: got %v, want errJavyUnavailable", err)
	}
}

// TestEngineFromStringStillAcceptsJavy ensures the name parser is unchanged
// in the slim build; renderer creation is where the error surfaces.
func TestEngineFromStringStillAcceptsJavy(t *testing.T) {
	got, err := EngineFromString("javy")
	if err != nil || got != EngineJavy {
		t.Errorf("EngineFromString(javy) = %v, %v; want EngineJavy, nil", got, err)
	}
}
