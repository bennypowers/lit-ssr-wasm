// Package litssr provides Go bindings for server-side rendering Lit
// components to HTML with Declarative Shadow DOM.
//
// Two engines are available:
//
//   - EngineQjs (default): the fastschema/qjs QuickJS-ng engine --
//     pure Go, no WASM artifacts, no external toolchain, faster
//     worker init, and top-level await support without bytecode
//     caveats.
//   - EngineJavy: a Javy-compiled QuickJS WASM module run under
//     wazero, a pure-Go WASM runtime. No CGo, no Node.js sidecar --
//     a single embedded .wasm blob. Required for the pre-compiled
//     bytecode constructors (CompileSource, NewFromBytecode).
//
// Building the package with the qjs_only tag excludes the Javy WASM
// artifacts entirely (a smaller binary for size-constrained deployments).
// In that mode EngineJavy, CompileSource, CompileFiles, and
// NewFromBytecode return an error directing the caller to rebuild
// without the tag.
//
// The renderer accepts bundled JavaScript component definitions at
// construction time; custom element discovery happens inside the
// engine: any element registered via customElements.define() is
// automatically rendered with DSD. Unregistered elements pass through
// unchanged.
//
// Usage:
//
//	source, _ := os.ReadFile("components.js")
//	renderer, err := litssr.New(ctx, string(source), 0)
//	if err != nil { ... }
//	defer renderer.Close(ctx)
//
//	html, err := renderer.RenderHTML(ctx, `<my-card>hello</my-card>`)
//
// To use the Javy WASM engine instead of the default:
//
//	renderer, _ := litssr.NewWithEngine(ctx, string(source), 0, litssr.EngineJavy)
//
// For faster worker init on the Javy engine, pre-compile source to
// QuickJS bytecode:
//
//	bytecode, _ := litssr.CompileSource(ctx, source)
//	renderer, _ := litssr.NewFromBytecode(ctx, bytecode, 0)
package litssr

import (
	"context"
	"fmt"
	"strings"

	"bennypowers.dev/lit-ssr-wasm/go/qjs"
)

// Engine selects the JavaScript engine used for rendering.
type Engine int

const (
	// EngineQjs runs Lit SSR via the fastschema/qjs QuickJS-ng engine:
	// pure Go, no WASM artifacts, no external toolchain. The default:
	// faster worker init and on par or faster rendering on the small-
	// core hosts typical of PHP/Drupal deployments. Supports
	// top-level await in components.
	EngineQjs Engine = iota
	// EngineJavy runs Lit SSR in a Javy-compiled QuickJS WASM module
	// via wazero. The historical engine; still required for the
	// pre-compiled bytecode constructors (CompileSource/NewFromBytecode).
	EngineJavy
)

// rendererImpl is the internal contract shared by the engine
// implementations.
type rendererImpl interface {
	RenderHTML(ctx context.Context, inputHTML string) (string, error)
	RenderBatch(ctx context.Context, inputs []string) ([]string, error)
	Close(ctx context.Context) error
}

// Renderer renders Lit elements to HTML with Declarative Shadow DOM
// using the selected engine. Safe for concurrent use.
type Renderer struct {
	impl rendererImpl
}

// New creates a renderer pool from pre-bundled JavaScript using the
// default engine (EngineQjs).
// componentSource must be ready to eval -- no import/export statements,
// no TypeScript syntax. Use NewFromFiles to bundle source files
// automatically with esbuild.
// If workers is 0, defaults to runtime.NumCPU().
func New(ctx context.Context, componentSource string, workers int) (*Renderer, error) {
	return NewWithEngine(ctx, componentSource, workers, EngineQjs)
}

// NewWithEngine creates a renderer pool using the given engine.
// See New for the componentSource contract.
func NewWithEngine(ctx context.Context, componentSource string, workers int, engine Engine) (*Renderer, error) {
	switch engine {
	case EngineJavy:
		impl, err := createRenderer(ctx, componentSource, workers)
		if err != nil {
			return nil, err
		}
		return &Renderer{impl: impl}, nil
	case EngineQjs:
		impl, err := qjs.New(ctx, componentSource, workers)
		if err != nil {
			return nil, err
		}
		return &Renderer{impl: impl}, nil
	default:
		return nil, fmt.Errorf("unknown engine %d (want EngineJavy or EngineQjs)", engine)
	}
}

// NewFromFiles bundles JS/TS source files with esbuild and creates
// a renderer pool using the default engine (EngineQjs).
// Handles import/export statements, TypeScript, CSS module imports,
// and lit-ssr-wasm shim bridging automatically.
// If workers is 0, defaults to runtime.NumCPU().
func NewFromFiles(ctx context.Context, files []string, workers int) (*Renderer, error) {
	return NewFromFilesWithEngine(ctx, files, workers, EngineQjs)
}

// NewFromFilesWithEngine bundles JS/TS source files with esbuild and
// creates a renderer pool using the given engine.
// If workers is 0, defaults to runtime.NumCPU().
func NewFromFilesWithEngine(ctx context.Context, files []string, workers int, engine Engine) (*Renderer, error) {
	source, err := bundleFiles(files)
	if err != nil {
		return nil, err
	}
	return NewWithEngine(ctx, source, workers, engine)
}

// RenderHTML sends HTML to a worker and returns the rendered result.
// Safe for concurrent use. Input HTML is not sanitized; callers must
// ensure it is trusted to prevent XSS.
func (r *Renderer) RenderHTML(ctx context.Context, inputHTML string) (string, error) {
	return r.impl.RenderHTML(ctx, inputHTML)
}

// RenderBatch renders multiple HTML strings, distributing across workers.
// Returns results in the same order as inputs. Input HTML is not sanitized;
// callers must ensure it is trusted to prevent XSS.
func (r *Renderer) RenderBatch(ctx context.Context, inputs []string) ([]string, error) {
	return r.impl.RenderBatch(ctx, inputs)
}

// Close shuts down all workers and releases resources.
func (r *Renderer) Close(ctx context.Context) error {
	return r.impl.Close(ctx)
}

// EngineFromString maps a CLI-style engine name ("javy", "qjs") to an
// Engine. Unknown names are an error.
// The error carries no "litssr:" prefix so CLI wrappers (which add
// their own program prefix) do not double-prefix it.
func EngineFromString(name string) (Engine, error) {
	switch strings.ToLower(name) {
	case "javy":
		return EngineJavy, nil
	case "qjs":
		return EngineQjs, nil
	default:
		return 0, fmt.Errorf("unknown engine %q (want %q or %q)", name, "javy", "qjs")
	}
}
