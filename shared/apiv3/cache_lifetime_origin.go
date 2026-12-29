package apiv3

type CacheLifetimeOrigin string

const (
	CacheLifetimeMeasured  CacheLifetimeOrigin = "measured"
	CacheLifetimeRequested CacheLifetimeOrigin = "requested"
	CacheLifetimeUsual     CacheLifetimeOrigin = "usual"
	CacheLifetimeUnknown   CacheLifetimeOrigin = "unknown"
)

func AllCacheLifetimeOrigins() []CacheLifetimeOrigin {
	return []CacheLifetimeOrigin{
		CacheLifetimeMeasured,
		CacheLifetimeRequested,
		CacheLifetimeUsual,
		CacheLifetimeUnknown,
	}
}

func (o CacheLifetimeOrigin) Valid() bool {
	switch o {
	case CacheLifetimeMeasured, CacheLifetimeRequested, CacheLifetimeUsual, CacheLifetimeUnknown:
		return true
	default:
		return false
	}
}
