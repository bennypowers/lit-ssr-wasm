// Package jswrap holds helpers for preparing esbuild ESM output for
// eval in a QuickJS script context. Shared by the Javy and qjs
// engines; keep both wrap forms byte-stable -- golden tests depend on
// them.
package jswrap

import (
	"regexp"
	"strings"
)

// exportBlockRe matches a trailing export block produced by esbuild's
// ESM format. The block is always at the end of the output and lists
// re-exported bindings. It is safe to strip because element
// registration happens via customElements.define() side effects, not
// via exports.
var exportBlockRe = regexp.MustCompile(`(?m)^export\s*\{[^}]*\};\s*$`)

// trailingSemiRe matches trailing semicolons and whitespace.
var trailingSemiRe = regexp.MustCompile(`[;\s]+$`)

// StripExports removes the trailing esbuild ESM export block.
func StripExports(esm string) string {
	return exportBlockRe.ReplaceAllString(esm, "")
}

// WrapAsyncStatement strips the export block and wraps the result in
// an async IIFE statement so that top-level await works in QuickJS's
// eval() (which runs code as a script, not a module).
// Used by the Javy engine path (go/bundle.go).
func WrapAsyncStatement(esm string) string {
	return "(async function(){" + StripExports(esm) + "})();\n"
}

// WrapAsyncExpression is WrapAsyncStatement in expression form: the
// wrapped code evaluates to a Promise, which the qjs engine's Eval
// auto-awaits so async failures surface as eval errors.
// Used by the qjs engine path (go/qjs).
func WrapAsyncExpression(src string) string {
	if IsAsyncIIFE(src) {
		// Already wrapped (e.g. by bundleFiles via WrapAsyncStatement):
		// re-wrapping would detach the inner promise, swallowing async
		// init failures. Reuse it as the awaited expression.
		return trailingSemiRe.ReplaceAllString(src, "")
	}
	return "(async function(){" + StripExports(src) + "\n})()"
}

// IsAsyncIIFE reports whether src is already an async-IIFE-wrapped
// script, in either the statement form ("...})();") or the expression
// form ("...})()").
func IsAsyncIIFE(src string) bool {
	s := strings.TrimSpace(trailingSemiRe.ReplaceAllString(src, ""))
	return strings.HasPrefix(s, "(async function(){") && strings.HasSuffix(s, "})()")
}
