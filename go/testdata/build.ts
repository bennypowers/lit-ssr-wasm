/**
 * Build test components as a consumer would: esbuild + litSsrWasmPlugin.
 * Output goes to test-components.js (embedded by Go tests).
 */

import * as esbuild from 'esbuild';
import { litSsrWasmPlugin } from '../../src/esbuild-plugin.ts';
import { stubNodeBuiltins } from '../../src/esbuild-stubs.ts';
import { resolve } from 'node:path';

await esbuild.build({
  entryPoints: [resolve(import.meta.dirname!, 'test-components.ts')],
  outfile: resolve(import.meta.dirname!, 'test-components.js'),
  bundle: true,
  format: 'esm',
  target: 'es2022',
  platform: 'node',
  conditions: ['node'],
  define: { 'process.env.NODE_ENV': '"production"' },
  plugins: [litSsrWasmPlugin(), stubNodeBuiltins],
  minify: false,
  sourcemap: false,
});

console.log('Built test-components.js');

// TLA component fixture for the qjs spike (bundled like test-components,
// but the async IIFE wrap is applied by the Go host, as in bundle.go).
await esbuild.build({
  entryPoints: [resolve(import.meta.dirname!, 'tla-component.ts')],
  outfile: resolve(import.meta.dirname!, 'tla-component.js'),
  bundle: true,
  format: 'esm',
  target: 'es2022',
  platform: 'node',
  conditions: ['node'],
  define: { 'process.env.NODE_ENV': '"production"' },
  plugins: [litSsrWasmPlugin(), stubNodeBuiltins],
  minify: false,
  sourcemap: false,
});

console.log('Built tla-component.js');

// TLA component that rejects at init: regression fixture for the
// double-wrap bug (NewFromFilesWithEngine + EngineQjs must fail).
await esbuild.build({
  entryPoints: [resolve(import.meta.dirname!, 'tla-reject-component.ts')],
  outfile: resolve(import.meta.dirname!, 'tla-reject-component.js'),
  bundle: true,
  format: 'esm',
  target: 'es2022',
  platform: 'node',
  conditions: ['node'],
  define: { 'process.env.NODE_ENV': '"production"' },
  plugins: [litSsrWasmPlugin(), stubNodeBuiltins],
  minify: false,
  sourcemap: false,
});

// Component that throws during render: pins the render-error contract.
await esbuild.build({
  entryPoints: [resolve(import.meta.dirname!, 'throwing-component.ts')],
  outfile: resolve(import.meta.dirname!, 'throwing-component.js'),
  bundle: true,
  format: 'esm',
  target: 'es2022',
  platform: 'node',
  conditions: ['node'],
  define: { 'process.env.NODE_ENV': '"production"' },
  plugins: [litSsrWasmPlugin(), stubNodeBuiltins],
  minify: false,
  sourcemap: false,
});

console.log('Built tla-reject-component.js + throwing-component.js');
