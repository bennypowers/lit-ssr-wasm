// Package qjs provides a Lit SSR renderer based on the fastschema/qjs
// QuickJS-ng engine instead of a Javy-compiled WASM module.
//
// Unlike the Javy runtime (NUL-delimited stdin/stdout protocol), the qjs
// bundle exposes a global API (LitSsrQjs) that this package calls
// directly with Go/JS string conversion.
package qjs

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"sync"
	"time"

	fqjs "github.com/fastschema/qjs"

	"bennypowers.dev/lit-ssr-wasm/go/internal/jswrap"
)

//go:embed lit-ssr-qjs.js
var bundleSrc string

// ErrClosed is returned by RenderHTML and RenderBatch after Close has
// been called.
var ErrClosed = errors.New("litssr: renderer closed")

// InitTimeout bounds the component-source eval (including top-level
// await) during worker startup. A never-settling promise aborts with
// an error naming the timeout instead of hanging New forever. Tests
// may override it.
var InitTimeout = 30 * time.Second

// wrapSourceForEval prepares a component bundle for eval: strip the
// trailing esbuild export block and wrap in an async IIFE expression
// so top-level await works in QuickJS's eval() (which runs code as a
// script, not a module). Idempotent: an already-wrapped source (e.g.
// from bundleFiles) is passed through as the awaited expression.
// See internal/jswrap.
func wrapSourceForEval(src string) string {
	return jswrap.WrapAsyncExpression(src)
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

// worker wraps one qjs runtime. Each worker has exactly one consuming
// goroutine (runWorker), so renders on a worker are naturally
// serialized; fastschema/qjs additionally executes one script at a
// time per runtime.
type worker struct {
	rt     *fqjs.Runtime
	api    *fqjs.Value // the LitSsrQjs global object
	cancel context.CancelFunc
}

// Renderer manages a pool of qjs runtimes for rendering Lit elements
// to HTML with Declarative Shadow DOM.
type Renderer struct {
	workers []*worker
	work    chan request
	wg      sync.WaitGroup // tracks runWorker goroutines
	mu      sync.RWMutex   // guards closed and the work channel
	closed  bool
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
		w, err := newWorker(componentSource, InitTimeout)
		if err != nil {
			_ = r.Close(context.Background())
			return nil, fmt.Errorf("litssr: start worker %d: %w", i, err)
		}
		r.workers = append(r.workers, w)
		r.wg.Add(1)
		go r.runWorker(w)
	}

	return r, nil
}

func newWorker(componentSource string, timeout time.Duration) (*worker, error) {
	// The runtime is bound to a cancellable context so a hung init
	// (a top-level await that never settles) can be aborted: canceling
	// makes the blocked Eval return ErrRuntimeUnusable. cancel is also
	// the runtime's shutdown path, so Renderer.Close stays a clean
	// teardown. CloseOnContextDone adds a per-call context check --
	// one extra check per Eval/Invoke, not per JS operation.
	runtimeCtx, cancel := context.WithCancel(context.Background())
	// Route runtime console output (console.log from components) to
	// stderr: the CLI's stdout carries the NUL-delimited render
	// protocol and must not be interleaved with arbitrary text.
	rt, err := fqjs.New(fqjs.Option{
		Context:            runtimeCtx,
		CloseOnContextDone: true,
		Stdout:             os.Stderr,
		Stderr:             os.Stderr,
	})
	if err != nil {
		cancel()
		return nil, fmt.Errorf("litssr: create runtime: %w", err)
	}

	// Load the engine bundle (shims + Lit SSR harness).
	if _, err := rt.Eval("lit-ssr-qjs.js", fqjs.Code(bundleSrc)); err != nil {
		cancel()
		rt.Close()
		return nil, fmt.Errorf("litssr: eval engine bundle: %w", err)
	}

	// Grab the API object once; renders call its methods directly
	// (no per-render code string to parse).
	api, err := rt.Eval("api.js", fqjs.Code("LitSsrQjs"))
	if err != nil {
		cancel()
		rt.Close()
		return nil, fmt.Errorf("litssr: get API object: %w", err)
	}

	// Lock the global down so eval'd component sources cannot clobber
	// or rewire the engine API: the binding is non-writable and the
	// object itself is frozen.
	lockdown := `Object.defineProperty(globalThis, 'LitSsrQjs', {writable: false, configurable: false});
		Object.freeze(LitSsrQjs);`
	if _, err := rt.Eval("lock.js", fqjs.Code(lockdown)); err != nil {
		cancel()
		rt.Close()
		return nil, fmt.Errorf("litssr: lock API global: %w", err)
	}

	// Eval the component source (wrapped in an async IIFE for TLA).
	// qjs.Eval auto-awaits the returned promise, so registration --
	// including any top-level await -- completes before this call
	// returns, and async failures surface as Eval errors.
	// Watchdog: a component whose top-level await never settles would
	// block this Eval forever; cancel the runtime context to abort.
	timedOut := make(chan struct{}, 1)
	timer := time.AfterFunc(timeout, func() {
		timedOut <- struct{}{}
		cancel()
	})
	defer timer.Stop()
	if _, err := rt.Eval("components.js",
		fqjs.Code("LitSsrQjs.initSource("+jsString(wrapSourceForEval(componentSource))+")")); err != nil {
		cancel()
		rt.Close()
		select {
		case <-timedOut:
			return nil, fmt.Errorf("litssr: init timed out after %s (component top-level await never settled)", timeout)
		default:
		}
		return nil, fmt.Errorf("litssr: eval components: %w", err)
	}

	// The watchdog may have fired between a successful eval and
	// timer.Stop(); a canceled runtime would look healthy but fail
	// every render. Stop the timer, then treat a fired watchdog as a
	// failed init (the callback's channel send is buffered, so a
	// mid-flight callback is still observed here).
	timer.Stop()
	select {
	case <-timedOut:
		cancel()
		rt.Close()
		return nil, fmt.Errorf("litssr: init timed out after %s (component top-level await never settled)", timeout)
	default:
	}

	return &worker{rt: rt, api: api, cancel: cancel}, nil
}

func (w *worker) close() {
	w.cancel()
	w.rt.Close()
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

	// Direct method call: no code string to parse per render.
	v, err := w.api.Invoke("renderHTML", inputHTML)
	if err != nil {
		return "", fmt.Errorf("litssr: render: %w", err)
	}
	defer v.Free()
	return v.String(), nil
}

// send delivers a request to the pool. The RWMutex makes Close safe
// against concurrent senders: Close takes the write lock, so a send
// in flight completes (or errors) before the channel closes.
func (r *Renderer) send(ctx context.Context, req request) error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.closed {
		return ErrClosed
	}
	select {
	case r.work <- req:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// RenderHTML sends HTML to a worker and returns the rendered result.
// Safe for concurrent use. Input HTML is not sanitized; callers must
// ensure it is trusted to prevent XSS.
func (r *Renderer) RenderHTML(ctx context.Context, inputHTML string) (string, error) {
	resp := make(chan response, 1)
	if err := r.send(ctx, request{html: inputHTML, resp: resp}); err != nil {
		return "", err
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
		if err := r.send(ctx, request{html: html, resp: resp}); err != nil {
			return nil, err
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

// Close shuts down all workers and releases their runtimes. Safe to
// call more than once; RenderHTML/RenderBatch after Close return
// ErrClosed instead of panicking.
func (r *Renderer) Close(_ context.Context) error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	close(r.work)
	r.mu.Unlock()

	r.wg.Wait()
	for _, w := range r.workers {
		w.close()
	}
	return nil
}
