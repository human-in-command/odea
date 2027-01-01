//go:build !linux

package machine

func SystemScopes() Scopes { return Scopes{} }
