// Package qjsssr is a spike: Lit SSR rendering via the fastschema/qjs
// QuickJS-ng engine instead of a Javy-compiled WASM module.
//
// Unlike the Javy runtime (NUL-delimited stdin/stdout protocol), the qjs
// bundle exposes a global API (LitSsrQjs) that this package calls
// directly with Go/JS string conversion.
//
// Status: experimental, for evaluation only.
package qjsssr

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"regexp"
	"runtime"
	"strings"
	"sync"

	qjs "github.com/fastschema/qjs"
)

//go:embed lit-ssr-qjs.js
var bundleSrc string

// exportBlockRe matches a trailing export block produced by esbuild's
// ESM format (same as the main module's wrapESMForEval).
var exportBlockRe = regexp.MustCompile(`(?m)^export\s*\{[^}]*\};\s*$`)

// wrapSourceForEval strips the trailing export block and wraps the
// result in an async IIFE expression so top-level await works in
// QuickJS's eval() (which runs code as a script, not a module).
// Returns a promise-producing expression that the host Awaits.
func wrapSourceForEval(esm string) string {
	stripped := exportBlockRe.ReplaceAllString(esm, "")
	// The trailing newline terminates a possible line comment at the
	// end of the source before the closing wrapper.
	return "(async function(){" + stripped + "\n})()"
}

// jsString encodes a Go string as a JavaScript string literal.
func jsString(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		// json.Marshal on a string never fails.
		panic(err)
	}
	return string(b)
}

// request is sent to a worker via its channel.
type request struct {
	html string
	resp chan<- response
}

// response is returned from a worker.
type response struct {
	html string
	err  error
}

// worker wraps one qjs runtime. A runtime executes one script at a
// time; the mutex serializes access.
type worker struct {
	rt  *qjs.Runtime
	api *qjs.Value // the LitSsrQjs global object
	mu  sync.Mutex
}

// Renderer manages a pool of qjs runtimes for rendering Lit elements
// to HTML with Declarative Shadow DOM.
type Renderer struct {
	workers []*worker
	work    chan request
	wg      sync.WaitGroup
}

// New creates a renderer pool from pre-bundled JavaScript (same
// contract as litssr.New: eval-ready, no import/export/TypeScript).
// If workers is 0, defaults to runtime.NumCPU().
func New(_ context.Context, componentSource string, workers int) (*Renderer, error) {
	if workers <= 0 {
		workers = runtime.NumCPU()
	}

	r := &Renderer{work: make(chan request)}

	for i := range workers {
		w, err := newWorker(componentSource)
		if err != nil {
			r.Close(context.Background())
			return nil, fmt.Errorf("qjsssr: start worker %d: %w", i, err)
		}
		r.workers = append(r.workers, w)
		r.wg.Add(1)
		go r.runWorker(w)
	}

	return r, nil
}

func newWorker(componentSource string) (*worker, error) {
	rt, err := qjs.New()
	if err != nil {
		return nil, fmt.Errorf("qjsssr: create runtime: %w", err)
	}

	// Load the engine bundle (shims + Lit SSR harness).
	if _, err := rt.Eval("lit-ssr-qjs.js", qjs.Code(bundleSrc)); err != nil {
		rt.Close()
		return nil, fmt.Errorf("qjsssr: eval engine bundle: %w", err)
	}

	// Grab the API object once; renders call its methods directly
	// (no per-render code string to parse).
	api, err := rt.Eval("api.js", qjs.Code("LitSsrQjs"))
	if err != nil {
		rt.Close()
		return nil, fmt.Errorf("qjsssr: get API object: %w", err)
	}

	// Lock the global down so eval'd component sources cannot clobber
	// or rewire the engine API.
	if _, err := rt.Eval("lock.js", qjs.Code(
		`Object.defineProperty(globalThis, 'LitSsrQjs', {writable: false, configurable: false})`)); err != nil {
		rt.Close()
		return nil, fmt.Errorf("qjsssr: lock API global: %w", err)
	}

	// Eval the component source (wrapped in an async IIFE for TLA).
	// qjs.Eval auto-awaits the returned promise, so registration --
	// including any top-level await -- completes before this call
	// returns, and async failures surface as Eval errors.
	if _, err := rt.Eval("components.js",
		qjs.Code("LitSsrQjs.initSource("+jsString(wrapSourceForEval(componentSource))+")")); err != nil {
		rt.Close()
		return nil, fmt.Errorf("qjsssr: eval components: %w", err)
	}

	return &worker{rt: rt, api: api}, nil
}

func (r *Renderer) runWorker(w *worker) {
	defer r.wg.Done()
	for req := range r.work {
		html, err := w.render(req.html)
		req.resp <- response{html: html, err: err}
	}
}

func (w *worker) render(inputHTML string) (string, error) {
	// Mirror the Javy runtime-entry protocol: empty input is acked
	// with empty output instead of producing bare Lit SSR markers.
	if strings.TrimSpace(inputHTML) == "" {
		return "", nil
	}

	w.mu.Lock()
	defer w.mu.Unlock()

	// Direct method call: no code string to parse per render.
	v, err := w.api.Invoke("renderHTML", inputHTML)
	if err != nil {
		return "", fmt.Errorf("qjsssr: render: %w", err)
	}
	defer v.Free()
	return v.String(), nil
}

// RenderHTML sends HTML to a worker and returns the rendered result.
// Safe for concurrent use. Input HTML is not sanitized; callers must
// ensure it is trusted to prevent XSS.
func (r *Renderer) RenderHTML(ctx context.Context, inputHTML string) (string, error) {
	resp := make(chan response, 1)
	select {
	case r.work <- request{html: inputHTML, resp: resp}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	select {
	case res := <-resp:
		return res.html, res.err
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// RenderBatch renders multiple HTML strings, distributing across
// workers. Returns results in the same order as inputs. Input HTML is
// not sanitized; callers must ensure it is trusted to prevent XSS.
func (r *Renderer) RenderBatch(ctx context.Context, inputs []string) ([]string, error) {
	results := make([]string, len(inputs))
	resps := make([]chan response, len(inputs))

	for i, html := range inputs {
		resp := make(chan response, 1)
		resps[i] = resp
		select {
		case r.work <- request{html: html, resp: resp}:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	var firstErr error
	for i, resp := range resps {
		select {
		case res := <-resp:
			results[i] = res.html
			if res.err != nil && firstErr == nil {
				firstErr = res.err
			}
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}

	return results, firstErr
}

// Close shuts down all workers and releases their runtimes.
func (r *Renderer) Close(_ context.Context) error {
	close(r.work)
	r.wg.Wait()
	for _, w := range r.workers {
		w.rt.Close()
	}
	return nil
}
