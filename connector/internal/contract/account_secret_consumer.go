package contract

type AccountSecretConsumer interface {
	WireAccountSecrets(
		resolve func(provider, accountKey string) (AccountSecret, error),
		hasProvider func(provider string) bool,
	)
}
