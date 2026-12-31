package litssr

import (
	"context"
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"bennypowers.dev/lit-ssr-wasm/go/qjs"
)

//go:embed testdata/test-components.js
var testSource string

func newRenderer(t *testing.T) *Renderer {
	t.Helper()
	r, err := New(context.Background(), testSource, 2)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	t.Cleanup(func() { r.Close(context.Background()) })
	return r
}

func golden(t *testing.T, name string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".golden"))
	if err != nil {
		t.Fatalf("read golden %s: %v", name, err)
	}
	return string(data)
}

func TestNoDefinesPassthrough(t *testing.T) {
	r, err := New(context.Background(), "// no components here", 1)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	defer r.Close(context.Background())

	input := `<unknown-el>hello</unknown-el>`
	got, err := r.RenderHTML(context.Background(), input)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if !strings.Contains(got, input) {
		t.Errorf("expected passthrough content\ngot: %s", got)
	}
}

func TestCard(t *testing.T) {
	r := newRenderer(t)
	want := golden(t, "card")
	got, err := r.RenderHTML(context.Background(), `<test-card><h2 slot="header">Hi</h2><p>Body</p></test-card>`)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if got != want {
		t.Errorf("mismatch\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestBadge(t *testing.T) {
	r := newRenderer(t)
	want := golden(t, "badge")
	got, err := r.RenderHTML(context.Background(), `<test-badge state="success">up</test-badge>`)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if got != want {
		t.Errorf("mismatch\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestCSSStyleSheet(t *testing.T) {
	r := newRenderer(t)
	want := golden(t, "sheet")
	got, err := r.RenderHTML(context.Background(), `<test-sheet>styled</test-sheet>`)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if got != want {
		t.Errorf("mismatch\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestPassthrough(t *testing.T) {
	r := newRenderer(t)
	want := golden(t, "passthrough")
	got, err := r.RenderHTML(context.Background(), `<unknown-el>hello</unknown-el>`)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	if got != want {
		t.Errorf("mismatch\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestMultipleRenders(t *testing.T) {
	r := newRenderer(t)
	ctx := context.Background()
	want := golden(t, "card")

	for i := range 5 {
		got, err := r.RenderHTML(ctx, `<test-card><h2 slot="header">Hi</h2><p>Body</p></test-card>`)
		if err != nil {
			t.Fatalf("render %d: %v", i, err)
		}
		if got != want {
			t.Errorf("render %d: mismatch\ngot:\n%s\nwant:\n%s", i, got, want)
		}
	}
}

func TestBatch(t *testing.T) {
	r := newRenderer(t)
	inputs := []string{
		`<test-card><h2 slot="header">Hi</h2><p>Body</p></test-card>`,
		`<test-badge state="success">up</test-badge>`,
		`<test-sheet>styled</test-sheet>`,
		`<unknown-el>hello</unknown-el>`,
	}
	goldens := []string{"card", "badge", "sheet", "passthrough"}

	results, err := r.RenderBatch(context.Background(), inputs)
	if err != nil {
		t.Fatalf("RenderBatch: %v", err)
	}

	if len(results) != len(inputs) {
		t.Fatalf("got %d results, want %d", len(results), len(inputs))
	}

	for i, got := range results {
		want := golden(t, goldens[i])
		if got != want {
			t.Errorf("result %d (%s): mismatch\ngot:\n%s\nwant:\n%s", i, goldens[i], got, want)
		}
	}
}

func TestConcurrent(t *testing.T) {
	r := newRenderer(t)
	ctx := context.Background()
	want := golden(t, "card")

	var wg sync.WaitGroup
	errs := make(chan error, 20)

	for i := range 20 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			got, err := r.RenderHTML(ctx, `<test-card><h2 slot="header">Hi</h2><p>Body</p></test-card>`)
			if err != nil {
				errs <- fmt.Errorf("render %d: %w", i, err)
				return
			}
			if got != want {
				errs <- fmt.Errorf("render %d: mismatch", i)
			}
		}(i)
	}

	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
}

func TestCloseRace(t *testing.T) {
	for range 10 {
		r, err := New(context.Background(), testSource, 2)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		if err := r.Close(context.Background()); err != nil {
			t.Fatalf("Close: %v", err)
		}
	}
}

// The benchmarks in this file track the historical Javy-engine series
// (they predate the qjs engine and the default flip); they stay pinned
// to EngineJavy so benchstat comparisons remain apples-to-apples.
// qjs benchmarks live in go/qjs.
func BenchmarkNew(b *testing.B) {
	requireJavy(b)
	ctx := context.Background()
	for range b.N {
		r, err := NewWithEngine(ctx, testSource, 0, EngineJavy)
		if err != nil {
			b.Fatal(err)
		}
		if err := r.Close(ctx); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRenderHTML(b *testing.B) {
	requireJavy(b)
	r, err := NewWithEngine(context.Background(), testSource, 0, EngineJavy)
	if err != nil {
		b.Fatal(err)
	}
	defer r.Close(context.Background())

	ctx := context.Background()
	input := `<test-card><h2 slot="header">Bench</h2><p>Body</p></test-card>`

	b.ResetTimer()
	for range b.N {
		_, err := r.RenderHTML(ctx, input)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRenderBatch(b *testing.B) {
	requireJavy(b)
	r, err := NewWithEngine(context.Background(), testSource, 0, EngineJavy)
	if err != nil {
		b.Fatal(err)
	}
	defer r.Close(context.Background())

	ctx := context.Background()
	inputs := make([]string, 50)
	for i := range inputs {
		inputs[i] = `<test-card><h2 slot="header">Bench</h2><p>Body</p></test-card>`
	}

	b.ResetTimer()
	for range b.N {
		_, err := r.RenderBatch(ctx, inputs)
		if err != nil {
			b.Fatal(err)
		}
	}
}

func TestEngineParity(t *testing.T) {
	// Both engines must produce identical output for the same input.
	requireJavy(t)
	inputs := []string{
		`<test-card><h2 slot="header">Hi</h2><p>Body</p></test-card>`,
		`<test-badge state="info">ok</test-badge>`,
		`<test-sheet>styled</test-sheet>`,
		`<unknown-el>hello</unknown-el>`,
	}

	renderAll := func(engine Engine) []string {
		t.Helper()
		r, err := NewWithEngine(context.Background(), testSource, 2, engine)
		if err != nil {
			t.Fatalf("NewWithEngine(%v): %v", engine, err)
		}
		defer r.Close(context.Background())

		out := make([]string, len(inputs))
		for i, in := range inputs {
			got, err := r.RenderHTML(context.Background(), in)
			if err != nil {
				t.Fatalf("RenderHTML(%v, %d): %v", engine, i, err)
			}
			out[i] = got
		}
		return out
	}

	javyOut := renderAll(EngineJavy)
	qjsOut := renderAll(EngineQjs)

	for i := range inputs {
		if javyOut[i] != qjsOut[i] {
			t.Errorf("input %d: engine output mismatch\njavy: %s\nqjs:  %s", i, javyOut[i], qjsOut[i])
		}
	}
}

func TestEngineFromString(t *testing.T) {
	cases := []struct {
		in      string
		want    Engine
		wantErr bool
	}{
		{"javy", EngineJavy, false},
		{"JAVY", EngineJavy, false},
		{"qjs", EngineQjs, false},
		{"QJS", EngineQjs, false},
		{"v8", 0, true},
	}
	for _, tc := range cases {
		got, err := EngineFromString(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("EngineFromString(%q): expected error", tc.in)
			}
			continue
		}
		if err != nil {
			t.Errorf("EngineFromString(%q): %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("EngineFromString(%q) = %v, want %v", tc.in, got, tc.want)
		}
	}
}

func TestNewFromFilesWithEngineQjs(t *testing.T) {
	r, err := NewFromFilesWithEngine(context.Background(), []string{"testdata/test-components.ts"}, 1, EngineQjs)
	if err != nil {
		t.Fatalf("NewFromFilesWithEngine: %v", err)
	}
	defer r.Close(context.Background())

	got, err := r.RenderHTML(context.Background(), `<test-card><h2 slot="header">Hi</h2><p>Body</p></test-card>`)
	if err != nil {
		t.Fatalf("RenderHTML: %v", err)
	}
	want := golden(t, "card")
	if got != want {
		t.Errorf("card mismatch\ngot:\n%s\nwant:\n%s", got, want)
	}
}

func TestQjsWorkersDefaultAndPartialInitFailure(t *testing.T) {
	// workers=0 defaults to NumCPU
	r, err := NewWithEngine(context.Background(), testSource, 0, EngineQjs)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}
	defer r.Close(context.Background())

	// A failing source with multiple workers must clean up partially
	// started workers without deadlock.
	_, err = NewWithEngine(context.Background(), "throw new Error('boom')", 4, EngineQjs)
	if err == nil {
		t.Fatal("expected error from throwing component source")
	}
}

func TestNewWithEngineRejectsUnknownEngine(t *testing.T) {
	_, err := NewWithEngine(context.Background(), testSource, 1, Engine(42))
	if err == nil {
		t.Fatal("expected error for unknown Engine value")
	}
}

// TestNewFromFilesQjsTLAReject is a regression test for the double
// async-IIFE wrap: a component whose top-level await rejects must fail
// NewFromFilesWithEngine instead of yielding a silently broken renderer.
func TestNewFromFilesQjsTLAReject(t *testing.T) {
	_, err := NewFromFilesWithEngine(context.Background(), []string{"testdata/tla-reject-component.ts"}, 1, EngineQjs)
	if err == nil {
		t.Fatal("expected error from rejecting TLA component via NewFromFilesWithEngine")
	}
	if !strings.Contains(err.Error(), "tla-reject-boom") {
		t.Errorf("expected error to mention 'tla-reject-boom', got: %v", err)
	}
}

// TestRenderErrorParity pins the render-error contract across engines:
// a component that throws during render produces Lit SSR error
// placeholders (not a Go error), byte-identical across engines, and
// the renderer stays usable afterwards.
func TestRenderErrorParity(t *testing.T) {
	cardInput := `<test-card><h2 slot="header">Hi</h2><p>Body</p></test-card>`
	requireJavy(t)
	inputs := []string{`<throw-el></throw-el>`, cardInput}
	outs := map[Engine][]string{}
	for _, tc := range []struct {
		engine Engine
		name   string
	}{
		{EngineJavy, "javy"},
		{EngineQjs, "qjs"},
	} {
		r, err := NewFromFilesWithEngine(context.Background(), []string{"testdata/throwing-component.ts", "testdata/test-components.ts"}, 1, tc.engine)
		if err != nil {
			t.Fatalf("%s: NewFromFilesWithEngine: %v", tc.name, err)
		}
		results := make([]string, len(inputs))
		errs := make([]error, len(inputs))
		for i, in := range inputs {
			got, err := r.RenderHTML(context.Background(), in)
			results[i] = got
			errs[i] = err
		}
		if err := r.Close(context.Background()); err != nil {
			t.Fatalf("%s: Close: %v", tc.name, err)
		}
		outs[tc.engine] = results
		if errs[0] == nil {
			t.Errorf("%s: expected error from throwing component render", tc.name)
		}
		if errs[1] != nil {
			t.Fatalf("%s: renderer unusable after throwing render: %v", tc.name, errs[1])
		}
	}
	// Throwing render output: empty on both engines.
	if outs[EngineJavy][0] != outs[EngineQjs][0] {
		t.Errorf("throwing render output mismatch\njavy: %q\nqjs:  %q", outs[EngineJavy][0], outs[EngineQjs][0])
	}
	// Recovery renders must produce the fully rendered card (DSD),
	// not a passthrough of the input.
	want := golden(t, "card")
	if outs[EngineJavy][1] != want {
		t.Errorf("javy recovery render is not the card golden\ngot:\n%s\nwant:\n%s", outs[EngineJavy][1], want)
	}
	if outs[EngineQjs][1] != want {
		t.Errorf("qjs recovery render is not the card golden\ngot:\n%s\nwant:\n%s", outs[EngineQjs][1], want)
	}
}

func TestJavyCloseIsIdempotentAndRejectsRenders(t *testing.T) {
	r, err := NewWithEngine(context.Background(), testSource, 1, EngineJavy)
	requireJavy(t)
	if err != nil {
		t.Fatalf("NewWithEngine: %v", err)
	}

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
	} else if !errors.Is(err, qjs.ErrClosed) {
		t.Errorf("expected ErrClosed, got: %v", err)
	}
}
