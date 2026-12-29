package apiv3

type CachePrecision string

const (
	CachePrecisionFixed       CachePrecision = "fixed"
	CachePrecisionApproximate CachePrecision = "approximate"
)

func AllCachePrecisions() []CachePrecision {
	return []CachePrecision{
		CachePrecisionFixed,
		CachePrecisionApproximate,
	}
}

func (p CachePrecision) Valid() bool {
	switch p {
	case CachePrecisionFixed, CachePrecisionApproximate:
		return true
	default:
		return false
	}
}
