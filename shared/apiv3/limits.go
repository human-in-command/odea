package apiv3

const (
	DeckQuestionMaxLen   = 120
	AttachmentNameMaxLen = 120

	WakeupBodyMaxLen        = 200000
	WakeupCommandTextMaxLen = 32000
	WakeupTimesMax          = 10000

	WarmHibernateDefaultIdleMinutes      = 45
	WarmHibernateMinIdleMinutes          = 10
	WarmHibernateMaxIdleMinutes          = 240
	WarmHibernateDefaultContextMin       = 50000
	WarmHibernateMinContextMin           = 10000
	WarmHibernateMaxContextMin           = 500000
	WarmHibernateDefaultFallbackRequests = 15
	WarmHibernateMinFallbackRequests     = 1
	WarmHibernateMaxFallbackRequests     = 10000
	WarmHibernateDefaultFallbackTokens   = int64(150000)
	WarmHibernateMinFallbackTokens       = int64(1000)
	WarmHibernateMaxFallbackTokens       = int64(100000000)
)
