package qjs

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func benchSource(b *testing.B) string {
	b.Helper()
	data, err := os.ReadFile(filepath.Join("..", "testdata", "test-components.js"))
	if err != nil {
		b.Fatalf("read test components: %v", err)
	}
	return string(data)
}

func BenchmarkNew(b *testing.B) {
	ctx := context.Background()
	for range b.N {
		r, err := New(ctx, benchSource(b), 0)
		if err != nil {
			b.Fatal(err)
		}
		if err := r.Close(ctx); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkRenderHTML(b *testing.B) {
	r, err := New(context.Background(), benchSource(b), 0)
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

func BenchmarkRenderBatch(b *testing.B) {
	r, err := New(context.Background(), benchSource(b), 0)
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = r.Close(context.Background()) }()

	ctx := context.Background()
	inputs := make([]string, 50)
	for i := range inputs {
		inputs[i] = `<test-card><h2 slot="header">Bench</h2><p>Body</p></test-card>`
	}

	b.ResetTimer()
	for range b.N {
		if _, err := r.RenderBatch(ctx, inputs); err != nil {
			b.Fatal(err)
		}
	}
}
