package auth

import (
	"strings"

	"odea/server/internal/domain"
)

// AuthCredentials carries raw transport-level authentication inputs extracted
// from an incoming HTTP request.
type AuthCredentials struct {
	MachineToken    domain.RedactedString
	SessionRef      string
	InterfaceCookie domain.RedactedString
	HasInterfaceHdr bool
	GatewayToken    domain.RedactedString
	RemoteIP        string
	UserAgent       string
}

// NewAuthCredentials constructs AuthCredentials; the tokens are held redacted.
func NewAuthCredentials(machineToken, sessionRef, interfaceCookie string, hasInterfaceHdr bool, gatewayToken, remoteIP, userAgent string) AuthCredentials {
	return AuthCredentials{
		MachineToken:    domain.RedactedString(machineToken),
		SessionRef:      strings.TrimSpace(sessionRef),
		InterfaceCookie: domain.RedactedString(interfaceCookie),
		HasInterfaceHdr: hasInterfaceHdr,
		GatewayToken:    domain.RedactedString(gatewayToken),
		RemoteIP:        strings.TrimSpace(remoteIP),
		UserAgent:       strings.TrimSpace(userAgent),
	}
}

// RawMachineToken returns the trimmed raw machine bearer token for verification.
func (c AuthCredentials) RawMachineToken() string { return strings.TrimSpace(string(c.MachineToken)) }

// RawInterfaceToken returns the trimmed raw UI session cookie token for verification.
func (c AuthCredentials) RawInterfaceToken() string {
	return strings.TrimSpace(string(c.InterfaceCookie))
}

// RawGatewayToken returns the trimmed raw guest gateway token for verification.
func (c AuthCredentials) RawGatewayToken() string { return strings.TrimSpace(string(c.GatewayToken)) }

// UISessionState describes the current browser interface session lock state.
type UISessionState struct {
	Authenticated bool
	SetupRequired bool
	CodeDefined   bool
	LoginRequired bool
	ShortCode     bool
	User          *domain.User
}
