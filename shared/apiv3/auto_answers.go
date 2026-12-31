package apiv3

// Closed lists and shapes of the automatic answer to a card.

// CardStakes is what a card commits when it is answered (messages.stakes).
type CardStakes string

// Card stakes.
const (
	CardStakesNone        CardStakes = "none"
	CardStakesAccess      CardStakes = "access"
	CardStakesPublication CardStakes = "publication"
	CardStakesSpending    CardStakes = "spending"
	CardStakesDeletion    CardStakes = "deletion"
	CardStakesMaxLevel    CardStakes = "max_level"
	CardStakesOther       CardStakes = "other"
)

// AllCardStakes returns every card stakes value.
func AllCardStakes() []CardStakes {
	return []CardStakes{
		CardStakesNone, CardStakesAccess, CardStakesPublication, CardStakesSpending,
		CardStakesDeletion, CardStakesMaxLevel, CardStakesOther,
	}
}

// Valid reports whether s is one of the closed list.
func (s CardStakes) Valid() bool {
	for _, v := range AllCardStakes() {
		if s == v {
			return true
		}
	}
	return false
}

// AutoAnswerThreshold is the confidence from which a card is answered
// automatically (users and repositories columns).
type AutoAnswerThreshold string

// Auto-answer thresholds.
const (
	AutoAnswerThresholdNever  AutoAnswerThreshold = "never"
	AutoAnswerThresholdFrom95 AutoAnswerThreshold = "from_95"
	AutoAnswerThresholdFrom90 AutoAnswerThreshold = "from_90"
	AutoAnswerThresholdFrom80 AutoAnswerThreshold = "from_80"
)

// AllAutoAnswerThresholds returns every threshold, strictest first.
func AllAutoAnswerThresholds() []AutoAnswerThreshold {
	return []AutoAnswerThreshold{
		AutoAnswerThresholdNever, AutoAnswerThresholdFrom95,
		AutoAnswerThresholdFrom90, AutoAnswerThresholdFrom80,
	}
}

// Valid reports whether t is one of the closed list.
func (t AutoAnswerThreshold) Valid() bool {
	for _, v := range AllAutoAnswerThresholds() {
		if t == v {
			return true
		}
	}
	return false
}

// AutoAnswerStatus is the state of an auto answer (auto_answers.status).
type AutoAnswerStatus string

// Auto-answer statuses.
const (
	AutoAnswerStatusHeld      AutoAnswerStatus = "held"
	AutoAnswerStatusSent      AutoAnswerStatus = "sent"
	AutoAnswerStatusCorrected AutoAnswerStatus = "corrected"
)

// AllAutoAnswerStatuses returns every status.
func AllAutoAnswerStatuses() []AutoAnswerStatus {
	return []AutoAnswerStatus{AutoAnswerStatusHeld, AutoAnswerStatusSent, AutoAnswerStatusCorrected}
}

// Valid reports whether s is one of the closed list.
func (s AutoAnswerStatus) Valid() bool {
	for _, v := range AllAutoAnswerStatuses() {
		if s == v {
			return true
		}
	}
	return false
}

// AutoAnswerReason is why a card stays with the human.
type AutoAnswerReason string

// Auto-answer reasons, in the order the rule checks them.
const (
	AutoAnswerReasonNoOptions        AutoAnswerReason = "no_options"
	AutoAnswerReasonNoRecommendation AutoAnswerReason = "no_recommendation"
	AutoAnswerReasonNoConfidence     AutoAnswerReason = "no_confidence"
	AutoAnswerReasonStakes           AutoAnswerReason = "stakes"
	AutoAnswerReasonForeignAuthor    AutoAnswerReason = "foreign_author"
	AutoAnswerReasonSharedThread     AutoAnswerReason = "shared_thread"
	AutoAnswerReasonSeveralHumans    AutoAnswerReason = "several_humans"
	AutoAnswerReasonEachAnswers      AutoAnswerReason = "each_answers"
	AutoAnswerReasonTimed            AutoAnswerReason = "timed"
	AutoAnswerReasonHeld             AutoAnswerReason = "held"
	AutoAnswerReasonOff              AutoAnswerReason = "off"
	AutoAnswerReasonBeforeSetting    AutoAnswerReason = "before_setting"
	AutoAnswerReasonBelowThreshold   AutoAnswerReason = "below_threshold"
)

// AllAutoAnswerReasons returns every reason, in the order the rule checks them.
func AllAutoAnswerReasons() []AutoAnswerReason {
	return []AutoAnswerReason{
		AutoAnswerReasonNoOptions, AutoAnswerReasonNoRecommendation, AutoAnswerReasonNoConfidence,
		AutoAnswerReasonStakes, AutoAnswerReasonForeignAuthor, AutoAnswerReasonSharedThread,
		AutoAnswerReasonSeveralHumans, AutoAnswerReasonEachAnswers, AutoAnswerReasonTimed, AutoAnswerReasonHeld, AutoAnswerReasonOff,
		AutoAnswerReasonBeforeSetting, AutoAnswerReasonBelowThreshold,
	}
}

// Valid reports whether r is one of the closed list.
func (r AutoAnswerReason) Valid() bool {
	for _, v := range AllAutoAnswerReasons() {
		if r == v {
			return true
		}
	}
	return false
}

// AutoAnswerScope says which setting governs a card: its project's, or the
// global one.
type AutoAnswerScope string

// Auto-answer scopes.
const (
	AutoAnswerScopeProject AutoAnswerScope = "project"
	AutoAnswerScopeGlobal  AutoAnswerScope = "global"
)

// AllAutoAnswerScopes returns every scope.
func AllAutoAnswerScopes() []AutoAnswerScope {
	return []AutoAnswerScope{AutoAnswerScopeProject, AutoAnswerScopeGlobal}
}

// Valid reports whether s is one of the closed list.
func (s AutoAnswerScope) Valid() bool {
	for _, v := range AllAutoAnswerScopes() {
		if s == v {
			return true
		}
	}
	return false
}

// AutoAnswerSetting is a threshold with the time of its last change. An absent
// global threshold reads as never; an absent project threshold reads as the
// global one.
type AutoAnswerSetting struct {
	Threshold AutoAnswerThreshold `json:"threshold"`
	SetAt     *string             `json:"set_at"`
}

// AutoAnswer is the single auto answer of a card (auto_answers row).
type AutoAnswer struct {
	AnswerMessageID *int64           `json:"answer_message_id"`
	CorrectedAt     *string          `json:"corrected_at"`
	MessageID       int64            `json:"message_id"`
	Option          *int             `json:"option"`
	PlannedAt       string           `json:"planned_at"`
	SentAt          *string          `json:"sent_at"`
	Status          AutoAnswerStatus `json:"status"`
}

// AutoAnswerFigures counts, for one threshold, what the human chose on the
// cards at or above it that they answered themselves.
type AutoAnswerFigures struct {
	Option1     int                 `json:"option_1"`
	OtherOption int                 `json:"other_option"`
	TextOnly    int                 `json:"text_only"`
	Threshold   AutoAnswerThreshold `json:"threshold"`
}

// AutoAnswerSettingsResponse is the global threshold with its figures.
type AutoAnswerSettingsResponse struct {
	Figures []AutoAnswerFigures `json:"figures"`
	Setting AutoAnswerSetting   `json:"setting"`
}

// AutoAnswerSettingsRequest changes the global threshold.
type AutoAnswerSettingsRequest struct {
	_         struct{}            `api:"inline"`
	Threshold AutoAnswerThreshold `json:"threshold" api:"required,type=string,enum=never|from_95|from_90|from_80,title=-"`
}

// AutoAnswerProjectSetting is a project's own threshold. A nil threshold means
// "same as global": the project follows the global one.
type AutoAnswerProjectSetting struct {
	Threshold *AutoAnswerThreshold `json:"threshold"`
	SetAt     *string              `json:"set_at"`
}

// AutoAnswerProjectSettingsResponse is a project's threshold, the global one it
// may follow, and the figures of the project.
type AutoAnswerProjectSettingsResponse struct {
	Figures []AutoAnswerFigures      `json:"figures"`
	Global  AutoAnswerSetting        `json:"global"`
	Setting AutoAnswerProjectSetting `json:"setting"`
}

// AutoAnswerProjectSettingsRequest changes a project's threshold; a nil
// threshold makes the project follow the global one again.
type AutoAnswerProjectSettingsRequest struct {
	_         struct{}             `api:"name=Apiv3AutoAnswerProjectSettingsRequest"`
	Threshold *AutoAnswerThreshold `json:"threshold"`
}

// AutoAnswerHoldResponse confirms that the human took a card.
type AutoAnswerHoldResponse struct {
	RequestID int64            `json:"request_id"`
	Status    AutoAnswerStatus `json:"status"`
}

// AutoAnswerCitingDecision is a decision that cites a card.
type AutoAnswerCitingDecision struct {
	ID       int64  `json:"id"`
	Text     string `json:"text"`
	ThreadID int64  `json:"thread_id"`
}

// AutoAnswerCorrectionFacts is what is known before correcting an automatic
// answer.
type AutoAnswerCorrectionFacts struct {
	// AgentMessages counts the messages of the card's session since the answer.
	AgentMessages int                        `json:"agent_messages"`
	Decisions     []AutoAnswerCitingDecision `json:"decisions"`
	// LaunchedSessions counts the launches asked by that session since.
	LaunchedSessions int `json:"launched_sessions"`
	// NobodyWillRead: the session ended and no successor is running.
	NobodyWillRead bool `json:"nobody_will_read"`
	// ProjectID is the card's project when the person owns it, or nil.
	ProjectID *int64 `json:"project_id"`
	// Threshold is the threshold that governs the card, and ThresholdScope the
	// setting it comes from: the project's own, or the global one.
	Threshold      AutoAnswerThreshold `json:"threshold"`
	ThresholdScope AutoAnswerScope     `json:"threshold_scope"`
	Received       bool                `json:"received"`
	RequestID      int64               `json:"request_id"`
	Status         AutoAnswerStatus    `json:"status"`
}

// AutoAnswerCorrectionRequest is the right answer: options, text, or both.
type AutoAnswerCorrectionRequest struct {
	_       struct{} `api:"inline"`
	Body    string   `json:"body" api:"title=-"`
	Options []int    `json:"options" api:"title=-"`
}

// AutoAnswerCorrectionResponse confirms a correction.
type AutoAnswerCorrectionResponse struct {
	MessageID int64            `json:"message_id"`
	RequestID int64            `json:"request_id"`
	Status    AutoAnswerStatus `json:"status"`
	ThreadID  int64            `json:"thread_id"`
}
