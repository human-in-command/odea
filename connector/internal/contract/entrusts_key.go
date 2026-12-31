package contract

type EntrustsKey interface {
	EntrustableKey(accountKey string) (AccountSecret, error)
}
