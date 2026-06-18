//go:build studio_readonly

package studio

// forcedReadOnly is true in this build: the studio was compiled with the
// `studio_readonly` build tag, which hard-forces read-only mode regardless of
// the options passed to Handler. Every write endpoint refuses with a clear 403
// and the raw-SQL editor rejects non-read statements — so a public,
// unauthenticated demo cannot be mutated even if the deploy forgets WithReadOnly
// or is otherwise misconfigured. Build it with:
//
//	go build -tags studio_readonly ./...
const forcedReadOnly = true
