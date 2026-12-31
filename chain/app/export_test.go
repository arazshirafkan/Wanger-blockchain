package app

import "testing"

// WriteStoresInParts gives stores back the way of iavl to write large changes in several parts, for one test.
func WriteStoresInParts(t testing.TB) {
	before := atomicLimit
	atomicLimit = 0
	t.Cleanup(func() { atomicLimit = before })
}

// ErrInconsistent is what the repair says when it refuses.
var ErrInconsistent = errInconsistent
