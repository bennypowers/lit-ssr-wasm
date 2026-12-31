//go:build !qjs_only

package litssr

import (
	"bufio"
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"runtime"
	"strings"
	"sync"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"

	"bennypowers.dev/lit-ssr-wasm/go/qjs"
)

//go:embed lit-ssr-runtime.wasm
var runtimeWasm []byte

// initRequest is sent once per worker to load component source.
type initRequest struct {
	Source string `json:"source"`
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

// worker is a long-running WASM instance that processes requests.
type worker struct {
	stdin  io.WriteCloser
	stdout *bufio.Reader
	stderr *stderrCollector
}

// stderrCollector accumulates stderr output from the WASM module.
type stderrCollector struct {
	mu  sync.Mutex
	buf []byte
}

func (s *stderrCollector) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buf = append(s.buf, p...)
	return len(p), nil
}

func (s *stderrCollector) drain() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := string(s.buf)
	s.buf = s.buf[:0]
	return out
}

// javyRenderer manages a pool of warm WASM instances for rendering Lit
// elements to HTML with Declarative Shadow DOM.
type javyRenderer struct {
	runtime  wazero.Runtime
	compiled wazero.CompiledModule
	workers  []*worker
	work     chan request
	wg       sync.WaitGroup // tracks runWorker goroutines
	wasmWg   sync.WaitGroup // tracks WASM instance goroutines
	mu       sync.RWMutex   // guards closed and the work channel
	closed   bool
}

// createRenderer starts a pool of Javy WASM workers.
func createRenderer(ctx context.Context, componentSource string, workers int) (*javyRenderer, error) {
	if workers <= 0 {
		workers = runtime.NumCPU()
	}

	rt := wazero.NewRuntime(ctx)

	if _, err := wasi_snapshot_preview1.Instantiate(ctx, rt); err != nil {
		rt.Close(ctx)
		return nil, fmt.Errorf("litssr: instantiate WASI: %w", err)
	}

	compiled, err := rt.CompileModule(ctx, runtimeWasm)
	if err != nil {
		rt.Close(ctx)
		return nil, fmt.Errorf("litssr: compile WASM: %w", err)
	}

	r := &javyRenderer{
		runtime:  rt,
		compiled: compiled,
		work:     make(chan request),
	}

	for i := range workers {
		w, err := r.startWorker(ctx, componentSource, i)
		if err != nil {
			r.Close(ctx)
			return nil, fmt.Errorf("litssr: start worker %d: %w", i, err)
		}
		r.workers = append(r.workers, w)
		r.wg.Add(1)
		go r.runWorker(w)
	}

	return r, nil
}

func (r *javyRenderer) startWorker(ctx context.Context, source string, _ int) (*worker, error) {
	stdinR, stdinW := io.Pipe()
	stdoutR, stdoutW := io.Pipe()
	stderr := &stderrCollector{}

	cfg := wazero.NewModuleConfig().
		WithName("").
		WithStdin(stdinR).
		WithStdout(stdoutW).
		WithStderr(stderr)

	r.wasmWg.Add(1)
	go func() {
		defer r.wasmWg.Done()
		_, err := r.runtime.InstantiateModule(ctx, r.compiled, cfg)
		if err != nil {
			// Close stdin so w.init() gets an error instead of blocking.
			stdinR.CloseWithError(err)
		}
		stdoutW.Close()
	}()

	w := &worker{
		stdin:  stdinW,
		stdout: bufio.NewReader(stdoutR),
		stderr: stderr,
	}

	if err := w.init(source); err != nil {
		stdinW.Close()
		return nil, err
	}

	return w, nil
}

// init sends the component source to the WASM worker.
// Called once per worker at startup. The WASM evals the source,
// registers custom elements, and acks with \0.
func (w *worker) init(source string) error {
	req := initRequest{Source: source}
	payload, err := json.Marshal(req)
	if err != nil {
		return fmt.Errorf("litssr: marshal init: %w", err)
	}
	payload = append(payload, '\n')

	if _, err := w.stdin.Write(payload); err != nil {
		return fmt.Errorf("litssr: write init: %w", err)
	}

	// Wait for ack (\0)
	_, err = w.stdout.ReadString('\x00')
	if err != nil {
		return fmt.Errorf("litssr: read init ack: %w", err)
	}

	if errMsg := strings.TrimSpace(w.stderr.drain()); errMsg != "" {
		return fmt.Errorf("litssr: init: %s", errMsg)
	}

	return nil
}

func (r *javyRenderer) runWorker(w *worker) {
	defer r.wg.Done()
	for req := range r.work {
		html, err := w.render(req.html)
		req.resp <- response{html: html, err: err}
	}
}

func (w *worker) render(inputHTML string) (string, error) {
	// Send raw HTML terminated by NUL (supports multi-line HTML).
	if _, err := io.WriteString(w.stdin, inputHTML+"\x00"); err != nil {
		return "", fmt.Errorf("litssr: write to worker: %w", err)
	}

	result, err := w.stdout.ReadString('\x00')
	if err != nil {
		return "", fmt.Errorf("litssr: read from worker: %w", err)
	}

	// Strip the trailing NUL
	result = result[:len(result)-1]

	if errMsg := strings.TrimSpace(w.stderr.drain()); errMsg != "" {
		if result == "" {
			return "", fmt.Errorf("litssr: %s", errMsg)
		}
		return result, fmt.Errorf("litssr warnings: %s", errMsg)
	}

	return result, nil
}

// RenderHTML sends HTML to a worker and returns the rendered result.
// Safe for concurrent use. Input HTML is not sanitized; callers must
// ensure it is trusted to prevent XSS.
// send delivers a request to the pool. The RWMutex makes Close safe
// against concurrent senders: Close takes the write lock, so a send
// in flight completes (or errors) before the channel closes.
func (r *javyRenderer) send(ctx context.Context, req request) error {
	r.mu.RLock()
	defer r.mu.RUnlock()
	if r.closed {
		return qjs.ErrClosed
	}
	select {
	case r.work <- req:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (r *javyRenderer) RenderHTML(ctx context.Context, inputHTML string) (string, error) {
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

// RenderBatch renders multiple HTML strings, distributing across workers.
// Returns results in the same order as inputs. Input HTML is not sanitized;
// callers must ensure it is trusted to prevent XSS.
func (r *javyRenderer) RenderBatch(ctx context.Context, inputs []string) ([]string, error) {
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

// Close shuts down all workers and releases resources. Safe to call
// more than once; RenderHTML/RenderBatch after Close return
// qjs.ErrClosed instead of panicking.
func (r *javyRenderer) Close(ctx context.Context) error {
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	close(r.work)
	r.mu.Unlock()

	r.wg.Wait() // wait for runWorker goroutines to drain
	for _, w := range r.workers {
		w.stdin.Close() // EOF causes WASM to exit its read loop
	}
	r.wasmWg.Wait() // wait for WASM instances to finish
	return r.runtime.Close(ctx)
}
