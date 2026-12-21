package auth

import (
	"strings"

	"odea/server/internal/domain"
)

// AuthCredentials carries raw transport-level authentication inputs extracted
// from an incoming HTTP request.
type AuthCredentials struct {
	MachineToken      domain.RedactedString
	SessionRef        string
	InterfaceCookie   domain.RedactedString
	HasInterfaceHdr   bool
	GatewayToken      domain.RedactedString
	RemoteIP          string
	UserAgent         string
	rawMachineToken   string
	rawInterfaceToken string
	rawGatewayToken   string
}

// NewAuthCredentials constructs AuthCredentials while keeping raw secrets
// unexported for logging safety.
func NewAuthCredentials(machineToken, sessionRef, interfaceCookie string, hasInterfaceHdr bool, gatewayToken, remoteIP, userAgent string) AuthCredentials {
	return AuthCredentials{
		MachineToken:      domain.RedactedString(machineToken),
		SessionRef:        strings.TrimSpace(sessionRef),
		InterfaceCookie:   domain.RedactedString(interfaceCookie),
		HasInterfaceHdr:   hasInterfaceHdr,
		GatewayToken:      domain.RedactedString(gatewayToken),
		RemoteIP:          strings.TrimSpace(remoteIP),
		UserAgent:         strings.TrimSpace(userAgent),
		rawMachineToken:   strings.TrimSpace(machineToken),
		rawInterfaceToken: strings.TrimSpace(interfaceCookie),
		rawGatewayToken:   strings.TrimSpace(gatewayToken),
	}
}

// RawMachineToken returns the trimmed raw machine bearer token for verification.
func (c AuthCredentials) RawMachineToken() string { return c.rawMachineToken }

// RawInterfaceToken returns the trimmed raw UI session cookie token for verification.
func (c AuthCredentials) RawInterfaceToken() string { return c.rawInterfaceToken }

// RawGatewayToken returns the trimmed raw guest gateway token for verification.
func (c AuthCredentials) RawGatewayToken() string { return c.rawGatewayToken }

// UISessionState describes the current browser interface session lock state.
type UISessionState struct {
	Authenticated bool
	SetupRequired bool
	CodeDefined   bool
	LoginRequired bool
	ShortCode     bool
	User          *domain.User
}
