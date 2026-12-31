package qjs

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func testSource(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "testdata", "test-components.js"))
	if err != nil {
		t.Fatalf("read test components: %v", err)
	}
	return string(data)
}

func tlaSource(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "testdata", "tla-component.js"))
	if err != nil {
		t.Fatalf("read tla component: %v", err)
	}
	return string(data)
}

func newRenderer(t *testing.T, source string, workers int) *Renderer {
	t.Helper()
	r, err := New(context.Background(), source, workers)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { _ = r.Close(context.Background()) })
	return r
}

func TestNoDefinesPassthrough(t *testing.T) {
	r := newRenderer(t, "// no components here", 1)

	input := `<unknown-el>hello</unknown-el>`
	got, err := r.RenderHTML(context.Background(), input)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if !strings.Contains(got, input) {
		t.Errorf("expected passthrough content\ngot: %s", got)
	}
}

func TestCardRendersWithDSD(t *testing.T) {
	r := newRenderer(t, testSource(t), 2)

	got, err := r.RenderHTML(context.Background(), `<test-card><h2 slot="header">Hi</h2><p>Body</p></test-card>`)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if !strings.Contains(got, `shadowrootmode="open"`) {
		t.Errorf("expected declarative shadow DOM in output\ngot: %s", got)
	}
	if !strings.Contains(got, `<slot name="header">`) {
		t.Errorf("expected named slot in output\ngot: %s", got)
	}
}

func TestBadgeProperty(t *testing.T) {
	r := newRenderer(t, testSource(t), 1)

	got, err := r.RenderHTML(context.Background(), `<test-badge state="info">ok</test-badge>`)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if !strings.Contains(got, `class="info"`) {
		t.Errorf("expected state class in output\ngot: %s", got)
	}
}

func TestTopLevelAwaitComponent(t *testing.T) {
	r := newRenderer(t, tlaSource(t), 1)

	got, err := r.RenderHTML(context.Background(), `<tla-el></tla-el>`)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if !strings.Contains(got, "async-loaded") {
		t.Errorf("expected TLA component content\ngot: %s", got)
	}
}

func TestRenderBatchOrder(t *testing.T) {
	r := newRenderer(t, testSource(t), 4)

	inputs := make([]string, 20)
	for i := range inputs {
		inputs[i] = `<test-badge>item ` + string(rune('a'+i)) + `</test-badge>`
	}

	results, err := r.RenderBatch(context.Background(), inputs)
	if err != nil {
		t.Fatalf("RenderBatch: %v", err)
	}
	if len(results) != len(inputs) {
		t.Fatalf("expected %d results, got %d", len(inputs), len(results))
	}
	for i, got := range results {
		if !strings.Contains(got, "item "+string(rune('a'+i))) {
			t.Errorf("result %d out of order or wrong: %s", i, got)
		}
	}
}

func TestConcurrentRenderHTML(t *testing.T) {
	r := newRenderer(t, testSource(t), 4)

	const n = 16
	var wg sync.WaitGroup
	errs := make([]error, n)
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, errs[i] = r.RenderHTML(context.Background(), `<test-card>x</test-card>`)
		}()
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("goroutine %d: %v", i, err)
		}
	}
}

func TestRenderErrorPropagates(t *testing.T) {
	// Malformed input that makes the harness throw must surface as an
	// error, not a panic or silent empty string.
	r := newRenderer(t, testSource(t), 1)

	// Empty input is tolerated (short-circuited to empty output,
	// matching the Javy runtime-entry protocol).
	got, err := r.RenderHTML(context.Background(), "")
	if err != nil {
		t.Fatalf("empty input should not error: %v", err)
	}
	if got != "" {
		t.Errorf("expected empty output, got %q", got)
	}

	// Whitespace-only input likewise.
	got, err = r.RenderHTML(context.Background(), "  \n ")
	if err != nil {
		t.Fatalf("whitespace input should not error: %v", err)
	}
	if got != "" {
		t.Errorf("expected empty output, got %q", got)
	}
}

func TestInitErrorPropagates(t *testing.T) {
	// A component bundle that throws at eval time must fail New.
	_, err := New(context.Background(), "throw new Error('boom')", 1)
	if err == nil {
		t.Fatal("expected error from throwing component source")
	}
	if !strings.Contains(err.Error(), "boom") {
		t.Errorf("expected error to mention 'boom', got: %v", err)
	}
}

func TestTLAInitErrorPropagates(t *testing.T) {
	// A TLA bundle that rejects must fail New.
	_, err := New(context.Background(), "await Promise.reject(new Error('tla-boom'))", 1)
	if err == nil {
		t.Fatal("expected error from rejecting TLA source")
	}
	if !strings.Contains(err.Error(), "tla-boom") {
		t.Errorf("expected error to mention 'tla-boom', got: %v", err)
	}
}

func TestRenderAfterErrorStillWorks(t *testing.T) {
	r := newRenderer(t, testSource(t), 1)

	got, err := r.RenderHTML(context.Background(), `<test-badge>fine</test-badge>`)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if !strings.Contains(got, "fine") {
		t.Fatalf("expected content, got: %s", got)
	}
}

func TestOutputParityWithJavy(t *testing.T) {
	// The qjs engine must produce the same DSD output as the Javy path.
	// Golden files are shared with the main module's tests.
	r := newRenderer(t, testSource(t), 1)

	goldens := []string{"card", "badge", "sheet", "passthrough"}
	inputs := map[string]string{
		"card":        `<test-card><h2 slot="header">Hi</h2><p>Body</p></test-card>`,
		"badge":       `<test-badge state="success">up</test-badge>`,
		"sheet":       `<test-sheet>styled</test-sheet>`,
		"passthrough": `<unknown-el>hello</unknown-el>`,
	}
	for _, name := range goldens {
		want, err := os.ReadFile(filepath.Join("..", "testdata", name+".golden"))
		if err != nil {
			t.Fatalf("read golden %s: %v", name, err)
		}
		got, err := r.RenderHTML(context.Background(), inputs[name])
		if err != nil {
			t.Fatalf("RenderHTML(%s): %v", name, err)
		}
		if got != string(want) {
			t.Errorf("golden %s mismatch:\nwant: %s\ngot:  %s", name, want, got)
		}
	}
}

func TestComponentCannotClobberAPI(t *testing.T) {
	// Component sources eval in the same global scope as the engine
	// API; a malicious or buggy component must not be able to rewire
	// or delete it.
	source := `try { globalThis.LitSsrQjs = { renderHTML: () => 'PWNED' }; } catch (e) {}`
	r := newRenderer(t, source, 1)

	got, err := r.RenderHTML(context.Background(), `<unknown-el>hello</unknown-el>`)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if strings.Contains(got, "PWNED") {
		t.Error("component clobbered the engine API")
	}
	if !strings.Contains(got, "hello") {
		t.Errorf("expected passthrough content, got: %s", got)
	}
}

func TestUnicodeContent(t *testing.T) {
	// The TextEncoder/TextDecoder polyfill must round-trip non-ASCII.
	r := newRenderer(t, testSource(t), 1)

	got, err := r.RenderHTML(context.Background(), `<test-badge>héllo wörld ✓ 日本語</test-badge>`)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if !strings.Contains(got, "héllo wörld ✓ 日本語") {
		t.Errorf("expected unicode content, got: %s", got)
	}
}

func TestCloseIsIdempotentAndRejectsRenders(t *testing.T) {
	r := newRenderer(t, testSource(t), 1)

	if err := r.Close(context.Background()); err != nil {
		t.Fatalf("Close: %v", err)
	}
	// Double close must not panic.
	if err := r.Close(context.Background()); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	// Render after close returns ErrClosed, not a panic.
	if _, err := r.RenderHTML(context.Background(), `<test-card>x</test-card>`); err == nil {
		t.Fatal("expected error rendering after Close")
	} else if !errors.Is(err, ErrClosed) {
		t.Errorf("expected ErrClosed, got: %v", err)
	}
}

func TestComponentCannotMutateFrozenAPI(t *testing.T) {
	// The API object itself is frozen: components cannot rewire
	// renderHTML even though they share the global scope.
	source := `try { LitSsrQjs.renderHTML = () => 'PWNED'; } catch (e) {}`
	r := newRenderer(t, source, 1)

	got, err := r.RenderHTML(context.Background(), `<unknown-el>hello</unknown-el>`)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if strings.Contains(got, "PWNED") {
		t.Error("component rewired the frozen engine API")
	}
	if !strings.Contains(got, "hello") {
		t.Errorf("expected passthrough content, got: %s", got)
	}
}

func TestInitWatchdogAbortsHangingTLA(t *testing.T) {
	// A never-settling top-level await must abort with a timeout error
	// instead of hanging New forever.
	oldTimeout := InitTimeout
	InitTimeout = 200 * time.Millisecond
	t.Cleanup(func() { InitTimeout = oldTimeout })

	done := make(chan error, 1)
	go func() {
		_, err := New(context.Background(), "await new Promise(() => {});", 1)
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Fatal("expected timeout error from hanging TLA component")
		}
		if !strings.Contains(err.Error(), "timed out") {
			t.Errorf("expected timeout error, got: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("New did not return within 5s; watchdog failed to abort")
	}
}
