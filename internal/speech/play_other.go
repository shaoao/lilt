//go:build !darwin

package speech

// playFile has no player on platforms Lilt does not ship to yet; the clip
// still caches, and the call is a quiet no-op rather than an error.
func playFile(string) func() { return func() {} }
