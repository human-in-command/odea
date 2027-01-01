package domain

import (
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"

	"odea/shared/apiv3"
)

type SubscriptionSettingName = apiv3.SubscriptionSetting

const (
	SettingNoPreferredTool = "none"
	SettingDefaultCacheTTL = "default"
	SettingNoValue         = "none"
	settingWhyMaxRunes     = 500
)

func ProposableSettings() []apiv3.SubscriptionSetting {
	return slices.DeleteFunc(apiv3.AllSubscriptionSettings(), func(setting apiv3.SubscriptionSetting) bool {
		return setting == apiv3.SubscriptionSettingEntrustKey
	})
}

func (request SubscriptionRequest) AsksKey() bool {
	return request.Change == "" || request.Change == apiv3.SubscriptionSettingEntrustKey
}

func CheckSettingProposal(setting apiv3.SubscriptionSetting, why string) *Refusal {
	if !slices.Contains(ProposableSettings(), setting) {
		return InvalidInput(apiv3.CodeInvalidField, "setting is not one a session can propose.",
			"Send mode, preferred_tool, prompt_cache_ttl, credit_per_month_usd or credit_renews_on.")
	}
	if length := utf8.RuneCountInString(strings.TrimSpace(why)); length == 0 || length > settingWhyMaxRunes {
		return InvalidInput(apiv3.CodeInvalidField, "why must say in 1 to 500 characters why the owner should change it.",
			"Send why.")
	}
	return nil
}

func CheckSettingChanges(current, asked string) *Refusal {
	if current != asked {
		return nil
	}
	return Conflict(apiv3.CodeAlreadyResolved,
		fmt.Sprintf("This setting is already %q.", current), "Nothing to ask: the owner sees no card.")
}

func OpenSubscriptionRequestRefusal(open SubscriptionRequest) *Refusal {
	what := "its key"
	if !open.AsksKey() {
		what = fmt.Sprintf("its %s (%s)", open.Change, open.ValueAsked)
	}
	return Conflict(apiv3.CodeAlreadyResolved,
		"A request for this subscription is already open, about "+what+".",
		"Wait for its answer, or ask the owner to refuse it in For You.")
}

func settingLine(request SubscriptionRequest, label string) string {
	subject := fmt.Sprintf("Setting %s of %s (%s → %s)", request.Change, inertText(label),
		inertText(request.ValueBefore), inertText(request.ValueAsked))
	switch request.State {
	case apiv3.CredentialEntrustmentPending:
		return subject + ": Odea asks its owner. The card is in For You; nothing happens before the answer."
	case apiv3.CredentialEntrustmentDone:
		return subject + ": accepted by the owner and applied."
	case apiv3.CredentialEntrustmentRefused:
		return subject + ": refused by the owner. Nothing changed."
	case apiv3.CredentialEntrustmentExpired:
		return subject + ": expired without an answer. Nothing changed."
	default:
		return subject + ": nothing changed, the setting was no longer the one shown on the card."
	}
}
