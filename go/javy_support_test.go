//go:build !qjs_only

package litssr

import "testing"

// requireJavy is a no-op in the default build, where the Javy engine is
// available. In the qjs_only build the stub version skips the test.
func requireJavy(testing.TB) {}
