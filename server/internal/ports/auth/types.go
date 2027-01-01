package auth

import (
	"strings"

	"odea/server/internal/domain"
)

type AuthCredentials struct {
	MachineToken    domain.RedactedString
	SessionRef      string
	SessionSecret   domain.RedactedString
	InterfaceCookie domain.RedactedString
	HasInterfaceHdr bool
	GatewayToken    domain.RedactedString
	RemoteIP        string
	UserAgent       string
}

func NewAuthCredentials(machineToken, sessionRef string, sessionSecret domain.RedactedString, interfaceCookie string, hasInterfaceHdr bool, gatewayToken, remoteIP, userAgent string) AuthCredentials {
	return AuthCredentials{
		MachineToken:    domain.RedactedString(machineToken),
		SessionRef:      strings.TrimSpace(sessionRef),
		SessionSecret:   sessionSecret,
		InterfaceCookie: domain.RedactedString(interfaceCookie),
		HasInterfaceHdr: hasInterfaceHdr,
		GatewayToken:    domain.RedactedString(gatewayToken),
		RemoteIP:        strings.TrimSpace(remoteIP),
		UserAgent:       strings.TrimSpace(userAgent),
	}
}

func (c AuthCredentials) RawMachineToken() string { return strings.TrimSpace(string(c.MachineToken)) }

func (c AuthCredentials) RawSessionSecret() string { return strings.TrimSpace(string(c.SessionSecret)) }

func (c AuthCredentials) RawInterfaceToken() string {
	return strings.TrimSpace(string(c.InterfaceCookie))
}

func (c AuthCredentials) RawGatewayToken() string { return strings.TrimSpace(string(c.GatewayToken)) }

type UISessionState struct {
	Authenticated bool
	SetupRequired bool
	CodeDefined   bool
	LoginRequired bool
	ShortCode     bool
	User          *domain.User
}
