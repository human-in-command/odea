package domain

import "strings"

const (
	AliasOriginUser = "user"
	AliasOriginAuto = "auto"
)

func DefaultAccountKey(provider string) string {
	return strings.ToLower(strings.TrimSpace(provider)) + ":default"
}

func IsDefaultAccountKey(provider, key string) bool {
	return strings.EqualFold(strings.TrimSpace(key), DefaultAccountKey(provider))
}

type AccountMergeFacts struct {
	ID      int64
	Key     string
	Type    string
	Carried bool
}

type AccountMergePlan struct {
	GhostID  int64
	TargetID int64
}

// Anything else moves nothing: two candidates are a guess, and a carried account is in use.
func PlanDefaultAccountMerge(provider string, accounts []AccountMergeFacts) (AccountMergePlan, bool) {
	var ghost, target AccountMergeFacts
	identified := 0
	for _, a := range accounts {
		if IsDefaultAccountKey(provider, a.Key) {
			ghost = a
			continue
		}
		if strings.EqualFold(strings.TrimSpace(a.Type), AccountTypeAPI) {
			continue
		}
		identified++
		target = a
	}
	if ghost.ID == 0 || ghost.Carried || identified != 1 {
		return AccountMergePlan{}, false
	}
	return AccountMergePlan{GhostID: ghost.ID, TargetID: target.ID}, true
}

func SoleAccountID(accounts []AccountMergeFacts) (int64, bool) {
	if len(accounts) != 1 || strings.EqualFold(strings.TrimSpace(accounts[0].Type), AccountTypeAPI) {
		return 0, false
	}
	return accounts[0].ID, true
}

type AccountChoice struct {
	Kind  string
	State string
}

// Discarded is kept so that the audit log can say which ghost mark was set aside.
func MergeAccountChoices(ghost, target []AccountChoice) (copied, discarded []AccountChoice) {
	have := make(map[string]string, len(target))
	for _, c := range target {
		have[c.Kind] = c.State
	}
	for _, c := range ghost {
		state, ok := have[c.Kind]
		switch {
		case !ok:
			copied = append(copied, c)
		case state != c.State:
			discarded = append(discarded, c)
		}
	}
	return copied, discarded
}

func AliasApplies(origin string, identifiedAccounts int) bool {
	if origin == AliasOriginAuto {
		return identifiedAccounts == 1
	}
	return true
}
