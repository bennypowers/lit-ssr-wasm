/**
 * Entry point for the fastschema/qjs engine (spike).
 *
 * Instead of a stdin/stdout NUL protocol, exposes a global API that the
 * Go host calls directly:
 *
 *   LitSsrQjs.initSource(source) -> Promise  // eval component bundle
 *   LitSsrQjs.renderHTML(input)   -> string  // render HTML with DSD
 *
 * source must be an async-IIFE expression (Go wraps it, same as the
 * Javy runtime path) so top-level await works under eval().
 */

// Polyfills must come first: ssr-shims calls TextEncoder at render time.
import './qjs-polyfills.js';
// SSR shims must be installed before Lit loads.
import './ssr-css-fix.js';
import './ssr-shims.js';

import { processHTML } from './harness/render.js';

/** Eval a (Go-wrapped async IIFE) component bundle. Returns a promise. */
export function initSource(source: string): Promise<unknown> {
  return Promise.resolve((0, eval)(source));
}

/** Render HTML containing registered custom elements with DSD. */
export function renderHTML(input: string): string {
  return processHTML(input);
}
