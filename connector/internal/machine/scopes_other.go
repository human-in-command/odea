//go:build !linux

package machine

// SystemScopes: no scope is ever recorded outside Linux, nothing to stop.
func SystemScopes() Scopes { return Scopes{} }
