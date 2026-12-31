package domain

type ConsumptionPeriod string

const (
	ConsumptionPeriodToday  ConsumptionPeriod = "today"
	ConsumptionPeriod7Days  ConsumptionPeriod = "7d"
	ConsumptionPeriod30Days ConsumptionPeriod = "30d"
)
