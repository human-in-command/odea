package contract

type AccountSecretProvider interface {
	ResolveAccountSecret(accountKey string) (AccountSecret, error)
	HasAPIAccounts() bool
}
