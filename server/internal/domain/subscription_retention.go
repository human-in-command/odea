package domain

type RetentionProperty string

const (
	RetentionGuaranteed    RetentionProperty = "guaranteed"
	RetentionNotGuaranteed RetentionProperty = "not_guaranteed"
)
