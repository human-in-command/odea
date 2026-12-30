package contract

type ReadsSlots interface {
	ReadSlotsCondition(c LocalAccount) string
}
