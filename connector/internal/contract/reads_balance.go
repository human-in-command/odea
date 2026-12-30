package contract

type ReadsBalance interface {
	ReadBalanceCondition(c LocalAccount) string
}
