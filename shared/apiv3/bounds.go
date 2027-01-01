package apiv3

const (
	SubjectMinLen = 3
	SubjectMaxLen = 200

	MessageMinLen = 1
	MessageMaxLen = 32000
	SummaryMaxLen = 200

	LineMaxLen        = 300
	GoalMaxLen        = 600
	DecisionMaxLen    = 500
	MandateLineMaxLen = 200

	ThreadStepsMax       = 20
	ThreadStepsShownMax  = 7
	ThreadStepBodyMinLen = 1
	ThreadStepBodyMaxLen = 300

	RoleMinLen           = 1
	RoleMaxLen           = 60
	RepositoryRoleMaxLen = 1000

	PageLimitMin     = 1
	PageLimitDefault = 50
	PageLimitMax     = 200

	AttachmentMaxBytes   = 100 << 20
	EventPayloadMaxBytes = 7000 // Below PostgreSQL 8000-byte NOTIFY limit
)
