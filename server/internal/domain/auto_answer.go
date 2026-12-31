package domain

import (
	"strings"
	"time"

	"odea/shared/apiv3"
)

// AutoAnswerDelay is how long a card waits before its automatic answer leaves.
const AutoAnswerDelay = 2 * time.Minute

func AutoAnswerThresholdChoices() string {
	all := apiv3.AllAutoAnswerThresholds()
	names := make([]string, len(all))
	for i, t := range all {
		names[i] = string(t)
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

var autoAnswerMinConfidence = map[apiv3.AutoAnswerThreshold]int{
	apiv3.AutoAnswerThresholdFrom95: 95,
	apiv3.AutoAnswerThresholdFrom90: 90,
	apiv3.AutoAnswerThresholdFrom80: 80,
}

// AutoAnswerMinConfidence returns the least confidence a threshold accepts, and
// false for never (and for a value outside the closed list).
func AutoAnswerMinConfidence(t apiv3.AutoAnswerThreshold) (int, bool) {
	v, ok := autoAnswerMinConfidence[t]
	return v, ok
}

// CanTransitionAutoAnswer reports whether an auto answer may move from one
// status to another: sent to corrected only.
func CanTransitionAutoAnswer(from, to apiv3.AutoAnswerStatus) bool {
	return from == apiv3.AutoAnswerStatusSent && to == apiv3.AutoAnswerStatusCorrected
}

// ValidateConfidences reports whether confidences are well formed for a card of
// optionCount options: one integer 0-100 per option, in option order, total at
// most 100, option 1 holding the strict maximum.
func ValidateConfidences(confidences []int, optionCount int) bool {
	if optionCount < 1 || len(confidences) != optionCount {
		return false
	}
	total := 0
	for i, c := range confidences {
		if c < 0 || c > 100 {
			return false
		}
		if i > 0 && c >= confidences[0] {
			return false
		}
		total += c
	}
	return total <= 100
}

// AutoAnswerCard is what the rule reads of a card and of its thread. The caller
// computes the thread facts; the rule owns the decision.
type AutoAnswerCard struct {
	At          time.Time
	OptionCount int
	// Recommended is the zero-based index of the recommended option, or nil.
	Recommended *int
	Confidences []int
	Stakes      apiv3.CardStakes
	// AuthorForeign: the card was not posted by a session of the human it asks.
	AuthorForeign bool
	// ThreadShared: the thread has a participant outside the human's own team.
	ThreadShared bool
	// HumanCount is the number of humans in the thread.
	HumanCount int
	AnswerMode apiv3.QuestionAnswerMode
	// Held: the human holds the answer of this card.
	Held  bool
	Timed bool
}

type AutoAnswerSetting struct {
	Threshold apiv3.AutoAnswerThreshold
	SetAt     time.Time
}

// AutoAnswerThresholds are the two thresholds the rule reads. An absent global
// reads as never; an absent project threshold (nil, or an empty value) reads as
// the global one.
type AutoAnswerThresholds struct {
	Global  AutoAnswerSetting
	Project *AutoAnswerSetting
}

// governing returns the setting that decides a card, and the scope it comes from.
func (t AutoAnswerThresholds) governing() (AutoAnswerSetting, apiv3.AutoAnswerScope) {
	if t.Project != nil && t.Project.Threshold != "" {
		return *t.Project, apiv3.AutoAnswerScopeProject
	}
	if t.Global.Threshold == "" {
		return AutoAnswerSetting{Threshold: apiv3.AutoAnswerThresholdNever, SetAt: t.Global.SetAt}, apiv3.AutoAnswerScopeGlobal
	}
	return t.Global, apiv3.AutoAnswerScopeGlobal
}

func (t AutoAnswerThresholds) effective() AutoAnswerSetting {
	s, _ := t.governing()
	return s
}

// AutoAnswerPlan is the answer of PlanAutoAnswer: the departure time, or the
// reason the card stays with the human.
type AutoAnswerPlan struct {
	DepartAt time.Time
	Reason   apiv3.AutoAnswerReason
}

func (p AutoAnswerPlan) Answered() bool { return p.Reason == "" }

// PlanAutoAnswer decides whether a card is answered automatically. Reasons are
// checked in the order of apiv3.AllAutoAnswerReasons, so a reason does not move
// when a threshold changes. The departure is the card time plus AutoAnswerDelay,
// whether or not it is already past now. The project threshold, when set, replaces the
// global one in both directions. Nothing is stored before sending; now is the
// caller's clock reading: the ticket fixes the signature, and the departure
// depends on the card time alone, so the parameter is not used.
func PlanAutoAnswer(card AutoAnswerCard, thresholds AutoAnswerThresholds, _ time.Time) AutoAnswerPlan {
	if r := cardReason(card); r != "" {
		return AutoAnswerPlan{Reason: r}
	}
	set := thresholds.effective()
	floor, on := AutoAnswerMinConfidence(set.Threshold)
	switch {
	case !on:
		return AutoAnswerPlan{Reason: apiv3.AutoAnswerReasonOff}
	case card.At.Before(set.SetAt):
		return AutoAnswerPlan{Reason: apiv3.AutoAnswerReasonBeforeSetting}
	case card.Confidences[0] < floor:
		return AutoAnswerPlan{Reason: apiv3.AutoAnswerReasonBelowThreshold}
	}
	return AutoAnswerPlan{DepartAt: card.At.Add(AutoAnswerDelay)}
}

// cardReason applies the checks that do not read a threshold.
func cardReason(card AutoAnswerCard) apiv3.AutoAnswerReason {
	switch {
	case card.OptionCount < 1:
		return apiv3.AutoAnswerReasonNoOptions
	case card.Recommended == nil || *card.Recommended != 0:
		return apiv3.AutoAnswerReasonNoRecommendation
	case !ValidateConfidences(card.Confidences, card.OptionCount):
		return apiv3.AutoAnswerReasonNoConfidence
	case card.Stakes != apiv3.CardStakesNone:
		return apiv3.AutoAnswerReasonStakes
	case card.AuthorForeign:
		return apiv3.AutoAnswerReasonForeignAuthor
	case card.ThreadShared:
		return apiv3.AutoAnswerReasonSharedThread
	case card.HumanCount > 1:
		return apiv3.AutoAnswerReasonSeveralHumans
	case card.AnswerMode == apiv3.QuestionAnswerModeEach:
		return apiv3.AutoAnswerReasonEachAnswers
	case card.Timed:
		return apiv3.AutoAnswerReasonTimed
	case card.Held:
		return apiv3.AutoAnswerReasonHeld
	}
	return ""
}

// AutomaticField is the one decider of the wire field "automatic": only a
// signed-in human is told that an answer was automatic. For anyone else, and
// for any other answer, the field is absent, never false.
func AutomaticField(actor Actor, automatic bool) *bool {
	if actor.Kind != ActorOperator || !automatic {
		return nil
	}
	return &automatic
}
