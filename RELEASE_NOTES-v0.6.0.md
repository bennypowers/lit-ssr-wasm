# lit-ssr-wasm v0.6.0 release notes

## The headline: one static binary, zero WASM baggage, pure Go

If your server running so hot that adding a new moving part terrifies you, this release is for you. The default rendering engine is now [fastschema/qjs](https://github.com/fastschema/qjs) (QuickJS-ng): pure Go, no CGo, no Node.js, no Javy toolchain, no plugin WASM to ship. You compile one static binary and you are done.

Both engines produce byte-identical output, verified by golden tests and cross-engine parity tests across the fixture corpus (card, badge, CSS style sheet, passthrough, throwing components, top-level await).

## New in this release

### Pure-Go qjs engine, now the default

- `New`, `NewFromFiles`, and the CLI's `--engine` flag all default to `qjs`
- Worker init is roughly 3x faster than the WASM eval path (205ms vs 640ms on a 2-vCPU CI runner, pool of workers)
- Rendering is on par or faster on small-core hosts, which is the shape of most PHP/Drupal boxes; the WASM engine stays available via `--engine=javy` and `NewWithEngine` for the many-core case
- Components may use top-level await, with no bytecode caveats
- A never-settling top-level await no longer hangs startup: init aborts with a clear timeout error after 30 seconds (`qjs.InitTimeout` is overridable)
- Component `console.log` output goes to stderr, so the NUL-delimited stdout protocol stays clean for PHP consumers

### New Go API

- `litssr.Engine` with `EngineQjs` (default) and `EngineJavy`
- `NewWithEngine(ctx, source, workers, engine)` and `NewFromFilesWithEngine(ctx, files, workers, engine)`
- `EngineFromString("qjs" | "javy")` for CLI-style engine names
- Invalid engine values are now an error instead of a silent fallback to Javy
- `qjs.ErrClosed`: renders after `Close` return a clean error instead of panicking; `Close` is idempotent on both engines

### CLI

- `--engine=qjs` (default) or `--engine=javy` on both stdin mode and the `render` subcommand
- Engine-selection errors no longer double-prefix in CLI output, and a bad engine name is reported clearly

### Reliability fixes

- A double-wrapped async component bundle could swallow init failures from rejecting top-level awaits; wrapping is now shared and idempotent (`internal/jswrap`)
- The qjs `Close`/render race that could panic on a closed channel is fixed (the Javy engine carries the historical pattern and is unchanged)
- The embedded qjs bundle is built directly into `go/qjs/` and declared as a build output, so it cannot go stale
- `npm run build` no longer requires Javy: it builds the JS engine bundles only. `npm run build:all` opts into the Javy WASM engine and demo builds, and copies the rebuilt runtime WASM into `go/`
- The TextEncoder/TextDecoder polyfill now follows WHATWG replacement semantics exactly (lone surrogates, truncated and overlong sequences, leading BOM), verified byte-for-byte against the native decoder for non-streaming input (the polyfill does not implement the `stream` option)

### Dependency updates

- fastschema/qjs v0.2.2 (fixes a bug that could crash the whole process when a script throws; snapshots API available for future fast-init work)
- esbuild 0.28.2 (npm and Go API in lockstep), @lit-labs/ssr 4.1.0 (output is byte-identical, goldens unchanged), lit 3.3.3, @rhds/elements 5, wireit 0.15
- TypeScript stays 5.9.x: the 7.x line is the Go-based rewrite without the compiler API that the demo build depends on

## Upgrade notes

- **Breaking:** the default engine changed from Javy WASM to qjs. If you need the previous behavior, pass `litssr.EngineJavy` to `NewWithEngine` or `--engine=javy` to the CLI. Output is identical either way, so most consumers need no change.
- The bytecode constructors (`CompileSource`, `CompileFiles`, `NewFromBytecode`) remain Javy-engine only; bytecode is tied to the Javy plugin's QuickJS build.
- Go module tag: `go/v0.6.0` (bennypowers.dev/lit-ssr-wasm/go). The CLI binary is unchanged in protocol: NUL-delimited HTML in, NUL-delimited HTML out.
- Error message prefixes from the qjs path are now `litssr:`; if you string-match on the old `litssr-qjs:` prefix from a pre-release build, update your matcher. (Backlit users are unaffected.)
- fastschema/qjs is a v0.x dependency without a semver compatibility guarantee upstream; this release pins v0.2.2.

## Numbers (2-vCPU CI runner, GOMAXPROCS=2, n=6)

| Metric | javy (WASM) | qjs (new default) |
|---|---|---|
| Pool init | 640ms | 205ms |
| Warm render | 818us | 772us |
| Batch of 50 | 21.0ms | 17.8ms |

On many-core hosts the Javy engine renders roughly 30% faster; pick per deployment with `--engine`.
