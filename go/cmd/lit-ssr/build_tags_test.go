//go:build !qjs_only

package main

// javyAvailable reports whether the Javy engine is compiled into this
// build. It drives the test-binary build flags in TestMain so that
// `go test -tags qjs_only` exercises the slim binary.
const javyAvailable = true
