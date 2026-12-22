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
		AutoAnswerReasonSeveralHumans, AutoAnswerReasonHeld, AutoAnswerReasonOff,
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
