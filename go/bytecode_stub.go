//go:build qjs_only

package litssr

import "context"

// CompileSource is the qjs_only stub: bytecode compilation requires the
// Javy plugin WASM, which is excluded from this build.
func CompileSource(context.Context, string) ([]byte, error) {
	return nil, errJavyUnavailable
}

// CompileFiles is the qjs_only stub: bytecode compilation requires the
// Javy plugin WASM, which is excluded from this build.
func CompileFiles(context.Context, []string) ([]byte, error) {
	return nil, errJavyUnavailable
}

// NewFromBytecode is the qjs_only stub: bytecode rendering requires the
// Javy plugin WASM, which is excluded from this build.
func NewFromBytecode(context.Context, []byte, int) (*Renderer, error) {
	return nil, errJavyUnavailable
}
