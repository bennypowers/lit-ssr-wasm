//go:build qjs_only

package litssr

import (
	"context"
	"errors"
)

// errJavyUnavailable is returned by every Javy-only entry point when the
// package was built with the qjs_only tag, which excludes the Javy WASM
// artifacts from the binary.
var errJavyUnavailable = errors.New("litssr: Javy engine not available in this build; rebuild without the qjs_only build tag to use EngineJavy or the bytecode API")

// createRenderer is the qjs_only stub for the Javy engine factory.
func createRenderer(context.Context, string, int) (rendererImpl, error) {
	return nil, errJavyUnavailable
}
