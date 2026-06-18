//go:build !studio_readonly

package studio

// forcedReadOnly reports whether the studio was compiled in hardened read-only
// mode. In the default build it is false, so read-only is opt-in at runtime via
// WithReadOnly. Build with `-tags studio_readonly` to force it on at compile
// time — see readonly_forced.go and Hardened.
const forcedReadOnly = false
