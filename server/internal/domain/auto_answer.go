package domain

import (
	"strings"
	"time"

	"odea/shared/apiv3"
)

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

func AutoAnswerMinConfidence(t apiv3.AutoAnswerThreshold) (int, bool) {
	v, ok := autoAnswerMinConfidence[t]
	return v, ok
}

func CanTransitionAutoAnswer(from, to apiv3.AutoAnswerStatus) bool {
	return from == apiv3.AutoAnswerStatusSent && to == apiv3.AutoAnswerStatusCorrected
}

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

// The caller computes the thread facts; the rule owns the decision.
type AutoAnswerCard struct {
	At            time.Time
	OptionCount   int
	Recommended   *int
	Confidences   []int
	Stakes        apiv3.CardStakes
	AuthorForeign bool
	ThreadShared  bool
	HumanCount    int
	AnswerMode    apiv3.QuestionAnswerMode
	Held          bool
	Timed         bool
}

type AutoAnswerSetting struct {
	Threshold apiv3.AutoAnswerThreshold
	SetAt     time.Time
}

type AutoAnswerThresholds struct {
	Global  AutoAnswerSetting
	Project *AutoAnswerSetting
}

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

type AutoAnswerPlan struct {
	DepartAt time.Time
	Reason   apiv3.AutoAnswerReason
}

func (p AutoAnswerPlan) Answered() bool { return p.Reason == "" }

// Reasons are checked in the order of apiv3.AllAutoAnswerReasons, so a reason does not move when a threshold changes.
// Nothing is stored before sending.
// The now parameter is unused: the ticket fixes the signature, and the departure depends on the card time alone.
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

// For anyone but a signed-in human, and for any other answer, the field is absent, never false.
func AutomaticField(actor Actor, automatic bool) *bool {
	if actor.Kind != ActorOperator || !automatic {
		return nil
	}
	return &automatic
}
