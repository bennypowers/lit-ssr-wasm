# lit-ssr-wasm

Server-side render [Lit][lit] web components from **any language**.

By default, [`@lit-labs/ssr`][lit-ssr] runs in [fastschema/qjs][qjs]
(QuickJS-ng): pure Go, no CGo, no WASM artifacts, no external toolchain.
An alternative [Javy][javy]-compiled QuickJS WASM engine, executed from Go
via [wazero][wazero], is available for the bytecode path and workloads that
favor it. Both engines produce byte-identical output.

The result: **Declarative Shadow DOM** injected into your HTML on the server,
giving users instant first paint with zero layout shift. No Node.js sidecar
required.

## Live Demo

**[Try it in your browser][demo]**

The demo runs the actual WASM module directly in the browser using a minimal
WASI shim.

---

## How It Works

1. **Point** the Go library or CLI at your component source files (TS or JS)
2. **esbuild** bundles them automatically with the correct Lit SSR plugins
3. **Pipe** HTML to stdin, get DSD-enhanced HTML from stdout

The engine bundle provides the SSR environment (DOM shims, `@lit-labs/ssr`
render engine, `btoa`/`atob`, `URL`, `CSS`, etc.). esbuild bundles Lit and
your component definitions into a self-contained script.

> **Note:** JavaScript dependencies referenced by your components (e.g. `lit`,
> `@lit-labs/*`) must be installed and resolvable via `node_modules`. The Go
> library and CLI do not install npm packages; they only bundle what esbuild
> can find on disk.

### Declarative Shadow DOM

The output includes `<template shadowrootmode="open">` elements containing the
component's styles and rendered shadow DOM. The browser attaches these as shadow
roots during HTML parsing, before any JavaScript runs. Users see styled, laid-out
content on first paint with zero layout shift.

---

## Quick Start

### Prerequisites

- [Node.js][nodejs] >= 22
- [Go][golang] >= 1.25 (for the Go library)
- [Javy][javy] >= 8.0 (only to rebuild the Javy WASM engine or the browser demo)

### Install and Build

```sh
npm install
npm run build     # Builds the JS engine bundles (no Javy needed)
```

The Go package embeds everything it needs: the qjs engine bundle is
built directly into `go/qjs/`, and the Javy WASM modules are committed.
After changing `src/qjs-entry.ts` or `src/qjs-polyfills.ts`, run
`npm run build` to refresh the embedded qjs bundle.

### Test with Go

```sh
cd go && go test -v
```

### Rebuild the WASM engine or the demo (optional)

```sh
npm run build:all   # Also builds the Javy WASM modules and the demo site
```

`build:wasm` copies the rebuilt runtime WASM into `go/`, so the Javy
engine's embedded artifact stays in sync. Requires Javy.

---

## Go Library

The `go/` directory contains a self-contained Go package. The default qjs
engine embeds a single prebuilt JS bundle; the Javy engine embeds its WASM
module via `//go:embed`. Either way, the renderer manages a pool of warm
engine instances for concurrent rendering.

```go
package main

import (
    "context"
    "fmt"
    "log"

    litssr "bennypowers.dev/lit-ssr-wasm/go"
)

func main() {
    ctx := context.Background()

    // From source files (esbuild bundles automatically)
    renderer, err := litssr.NewFromFiles(ctx, []string{
        "src/my-card.ts",
        "src/my-alert.ts",
    }, 0)
    if err != nil {
        log.Fatal(err)
    }
    defer renderer.Close(ctx)

    // Single render
    html, err := renderer.RenderHTML(ctx, `<my-card>Hello</my-card>`)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(html)

    // Batch render (distributed across workers)
    results, err := renderer.RenderBatch(ctx, []string{
        `<my-card>One</my-card>`,
        `<my-card>Two</my-card>`,
    })
    if err != nil {
        log.Fatal(err)
    }
    for _, r := range results {
        fmt.Println(r)
    }
}
```

### API

#### Creating a renderer

| Function | Description |
|---|---|
| `NewFromFiles(ctx, files, workers)` | Bundle source files with esbuild and create a renderer pool. Handles TS, CSS imports, lit shims. Uses the qjs engine. |
| `New(ctx, source, workers)` | Create a renderer pool from pre-bundled JS. No esbuild. Uses the qjs engine. |
| `NewWithEngine(ctx, source, workers, engine)` | Like `New`, but selects the engine: `litssr.EngineQjs` (default) or `litssr.EngineJavy`. |
| `NewFromFilesWithEngine(ctx, files, workers, engine)` | Like `NewFromFiles`, but selects the engine. |
| `NewFromBytecode(ctx, bytecode, workers)` | Create a renderer pool from pre-compiled QuickJS bytecode. Javy engine only. Fastest Javy init. |

#### Engines

Two interchangeable engines produce byte-identical output:

- **qjs** (default): Lit SSR runs via [fastschema/qjs][qjs] (QuickJS-ng):
  pure Go, no WASM artifacts, no external toolchain. Faster worker init
  and on par or faster rendering on the small-core hosts typical of
  PHP/Drupal deployments. Components may use top-level await.
- **javy**: Lit SSR runs in a Javy-compiled QuickJS WASM module under
  wazero. Also powers the pre-compiled bytecode path. Somewhat faster
  renders on many-core hosts.

```go
// explicit engine selection (New/NewFromFiles default to qjs)
renderer, err := litssr.NewWithEngine(ctx, string(source), 0, litssr.EngineJavy)
```

#### Bytecode compilation

| Function | Description |
|---|---|
| `CompileSource(ctx, source)` | Compile pre-bundled JS to QuickJS bytecode. |
| `CompileFiles(ctx, files)` | Bundle source files with esbuild and compile to bytecode. |

#### Rendering

| Function | Description |
|---|---|
| `RenderHTML(ctx, html)` | Render HTML with DSD. Concurrent-safe. |
| `RenderBatch(ctx, inputs)` | Batch render across workers. Ordered results. |
| `Close(ctx)` | Shut down workers and release resources. |

### Which constructor to use

- **`NewFromFiles`** -- simplest option. Pass your `.ts`/`.js` source files
  and esbuild handles bundling. Good for most use cases.
- **`New`** -- you already have a bundled JS string (e.g. from your own build
  pipeline). Skips esbuild.
- **`NewFromBytecode`** -- fastest worker init (~2.5x faster). Pre-compile
  your source to QuickJS bytecode once with `CompileSource`/`CompileFiles`,
  cache the bytecode, and reuse it across server restarts. Best for large
  bundles or many workers where init time matters.

All constructors automatically discover which custom elements are registered
by the source. No explicit element list is needed.

### Top-level await

Components that use top-level await (e.g. `await import('./ssr.js')`) are
supported by `New`, `NewFromFiles`, and the CLI. The esbuild pipeline bundles
as ESM and wraps the output in an async IIFE automatically.

> **Note:** `NewFromBytecode` does not currently support top-level await.
> The Javy plugin evaluates module-level Promises after the synchronous module
> body has already run, so `await` in the bytecode entry does not pause
> execution as expected. Components with TLA should use the runtime path.

```go
// Pre-compiled bytecode example
bytecode, err := litssr.CompileFiles(ctx, []string{"src/components.ts"})
// cache bytecode to disk if desired:
// os.WriteFile("ssr-bundle.qbc", bytecode, 0o644)

renderer, err := litssr.NewFromBytecode(ctx, bytecode, 0)
```

### Performance

| Metric | Value |
|---|---|
| qjs init (2 vCPU) | ~205ms |
| Warm render, qjs (2 vCPU) | ~0.77ms |
| Batch of 50, qjs (2 vCPU) | ~17.8ms |
| Go dependency | [wazero][wazero] + [fastschema/qjs][qjs] (pure Go, no CGo) |

---

## CLI

The `lit-ssr` binary accepts component source files as positional arguments,
or via `--dir` / `--skip-bundle`. Source files are bundled automatically with
esbuild. It reads NUL-terminated HTML from stdin and writes NUL-terminated
rendered HTML to stdout.

```sh
# Source files (bundled automatically with esbuild)
lit-ssr src/my-card.ts src/my-alert.ts

# Directory of source files
lit-ssr --dir ./components/

# Pre-built bundle (skips esbuild)
lit-ssr --skip-bundle dist/components.js

# Pure-Go engine (default); the WASM engine is opt-in
lit-ssr --engine=javy --dir ./components/
```

The NUL-delimited protocol is transparent to callers (e.g. PHP, Ruby).

### Slim build (qjs engine only)

For deployments where binary size matters (PHP/Drupal hosts shipping the
`lit-ssr` binary), a slim variant embeds only the qjs engine. Build it with
the `qjs_only` build tag:

```sh
cd go
make slim          # cross-compiles lit-ssr-slim-* into go/dist/bin/
# or a single platform:
CGO_ENABLED=0 go build -ldflags '-s -w' -tags qjs_only -o lit-ssr-slim ./cmd/lit-ssr
```

In the slim build the Javy WASM artifacts are not embedded, and the Javy-only
APIs degrade to a clear error instead of pulling in the extra bytes:

- CLI: `--engine=javy` fails with a message pointing at the `qjs_only` tag.
- Go library: `NewWithEngine(..., EngineJavy)`, `CompileSource`,
  `CompileFiles`, and `NewFromBytecode` return
  `"litssr: Javy engine not available in this build; rebuild without the
  qjs_only build tag..."`.

Rendering with the default qjs engine is identical in both builds. Use the
slim binary when consumers only ever render (the stdin NUL protocol or the
`render` subcommand) and never need `--engine=javy` or pre-compiled
bytecode. The default (untagged) build is unchanged and keeps both engines.

### SSR environment provided by the runtime

The WASM module sets up these globals before evaluating consumer code:

| Global | Source |
|---|---|
| `customElements`, `HTMLElement`, `Element` | `@lit-labs/ssr-dom-shim` |
| `CSSStyleSheet` (with `.cssText` getter) | `@lit-labs/ssr-dom-shim` + fix |
| `Event`, `CustomEvent`, `EventTarget` | `@lit-labs/ssr-dom-shim` |
| `Document`, `document`, `ShadowRoot` | Minimal shims |
| `btoa`, `atob` | Base64 encode/decode |
| `URL`, `URLSearchParams` | Minimal shims |
| `CSS.supports()`, `CSS.escape()` | No-op / identity |
| `MutationObserver`, `requestAnimationFrame` | No-op |

---

## Wire Protocol

The WASM module uses a two-phase protocol that keeps instances warm across
multiple renders, amortizing the ~350ms cold start.

### Phase 1: Init (once per worker)

```
stdin:  {"source":"..."}\n
stdout: \0  (ack)
```

The WASM evaluates the component source and registers custom elements.
Registered elements are automatically discovered and rendered with DSD;
unregistered elements pass through unchanged.

In **bytecode mode**, the source is already compiled into the bytecode, so the
init message is empty:

```
stdin:  {}\n
stdout: \0  (ack)
```

### Phase 2: Render (per request)

```
stdin:  <raw HTML>\0
stdout: <rendered HTML>\0
```

NUL-delimited on both sides so multi-line HTML is handled correctly.
Errors are written to stderr; on error, stdout gets an empty response (`\0`).
The module exits cleanly when stdin reaches EOF.

The Go library and CLI handle this protocol internally. External callers
use NUL-delimited HTML on both sides (the CLI translates).

---

## Project Structure

```
lit-ssr-wasm/
+-- src/
|   +-- harness/
|   |   +-- render.ts             # Core SSR pipeline
|   +-- io/
|   |   +-- javy.ts               # Javy.IO for WASM
|   |   +-- node.ts               # node:fs for Node.js
|   +-- components/               # Demo components (x-card, my-alert, etc.)
|   +-- runtime-entry.ts          # WASM entry: shims + eval + read loop
|   +-- bytecode-entry.ts         # Bytecode entry: shims + placeholder + read loop
|   +-- demo-entry.ts             # Demo site entry (components baked in)
|   +-- ssr-css-fix.ts            # CSSStyleSheet.prototype.cssText patch
|   +-- esbuild-plugin.ts         # litSsrWasmPlugin for consumers
|   +-- esbuild-stubs.ts          # stubNodeBuiltins for consumers
|   +-- ssr-rhds.ts               # SSR entry for demo site chrome
+-- scripts/
|   +-- build.ts                  # esbuild: JS bundles for Node + Javy
|   +-- build-demo.ts             # Assembles demo site into _site/
|   +-- dev-server.ts             # Live-reloading dev server
+-- go/
|   +-- litssr.go                 # Go package: worker pool using wazero
|   +-- bytecode.go               # Bytecode compilation + loading via Javy plugin
|   +-- litssr_test.go            # Tests + benchmarks
|   +-- cmd/lit-ssr/              # CLI binary
|   +-- testdata/                 # Test components + golden fixtures
|   +-- go.mod
+-- docs/                         # Demo site source
+-- _site/                        # Build output (gitignored)
```

---

## Relationship to Lit SSR WASM Issue

This project is a proof of concept responding to [lit/lit#4611][lit-issue],
which requested a WASM option for `@lit-labs/ssr`. Justin Fagnani (Lit
maintainer) commented:

> "It seems like a lot of it should be trying to run the existing SSR code
> within one of the JS-in-WASM toolchains. It would be great to see someone try
> that and report back."

This project proves it works: real Lit SSR, real LitElements, compiled to WASM
via Javy, callable from Go with zero Node.js dependency. Warm renders at 0.32ms
with a worker pool.

---

## License

MIT

<!-- Reference links -->
[lit]: https://lit.dev
[lit-ssr]: https://www.npmjs.com/package/@lit-labs/ssr
[lit-issue]: https://github.com/lit/lit/issues/4611
[javy]: https://github.com/bytecodealliance/javy
[wazero]: https://wazero.io
[qjs]: https://github.com/fastschema/qjs
[esbuild]: https://esbuild.github.io
[nodejs]: https://nodejs.org
[golang]: https://go.dev
[demo]: https://bennypowers.github.io/lit-ssr-wasm/compiled.html
[demo-runtime]: https://bennypowers.github.io/lit-ssr-wasm/runtime.html
