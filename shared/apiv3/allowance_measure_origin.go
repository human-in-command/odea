package apiv3

import "strings"

type AllowanceMeasureOrigin string

const (
	AllowanceMeasureOriginRead     AllowanceMeasureOrigin = "read"
	AllowanceMeasureOriginComputed AllowanceMeasureOrigin = "computed"
	AllowanceMeasureOriginDeclared AllowanceMeasureOrigin = "declared"
)

func AllAllowanceMeasureOrigins() []AllowanceMeasureOrigin {
	return []AllowanceMeasureOrigin{
		AllowanceMeasureOriginRead,
		AllowanceMeasureOriginComputed,
		AllowanceMeasureOriginDeclared,
	}
}

func (o AllowanceMeasureOrigin) Valid() bool {
	switch o {
	case AllowanceMeasureOriginRead, AllowanceMeasureOriginComputed, AllowanceMeasureOriginDeclared:
		return true
	default:
		return false
	}
}

func ParseAllowanceMeasureOrigin(raw string) (AllowanceMeasureOrigin, bool) {
	origin := AllowanceMeasureOrigin(strings.ToLower(strings.TrimSpace(raw)))
	return origin, origin.Valid()
}
