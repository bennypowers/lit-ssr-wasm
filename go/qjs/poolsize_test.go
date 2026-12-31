package qjs

import (
	"context"
	"testing"
)

// BenchmarkPoolSize isolates worker-pool overhead from engine cost by
// rendering through pools of varying size with a serial caller.
func benchmarkPoolSize(b *testing.B, workers int) {
	r, err := New(context.Background(), benchSource(b), workers)
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = r.Close(context.Background()) }()

	ctx := context.Background()
	input := `<test-card><h2 slot="header">Bench</h2><p>Body</p></test-card>`

	b.ResetTimer()
	for range b.N {
		if _, err := r.RenderHTML(ctx, input); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRenderHTMLWorkers1(b *testing.B)  { benchmarkPoolSize(b, 1) }
func BenchmarkRenderHTMLWorkers4(b *testing.B)  { benchmarkPoolSize(b, 4) }
func BenchmarkRenderHTMLWorkers48(b *testing.B) { benchmarkPoolSize(b, 48) }
