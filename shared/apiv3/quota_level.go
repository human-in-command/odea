package apiv3

type QuotaLevel string

const (
	QuotaLevelOpen    QuotaLevel = "open"
	QuotaLevelWarm    QuotaLevel = "warm"
	QuotaLevelWarn    QuotaLevel = "warn"
	QuotaLevelBlocked QuotaLevel = "blocked"
)

func AllQuotaLevels() []QuotaLevel {
	return []QuotaLevel{QuotaLevelOpen, QuotaLevelWarm, QuotaLevelWarn, QuotaLevelBlocked}
}

func (l QuotaLevel) Valid() bool {
	switch l {
	case QuotaLevelOpen, QuotaLevelWarm, QuotaLevelWarn, QuotaLevelBlocked:
		return true
	default:
		return false
	}
}
