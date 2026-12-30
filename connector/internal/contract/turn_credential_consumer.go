package contract

type TurnCredentialConsumer interface {
	WireTurnCredentials(resolve TurnCredentialResolver)
}
