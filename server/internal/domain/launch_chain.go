package domain

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"odea/shared/apiv3"
)

// Launch chain (#1007): each action links to its parent (ParentActionID), and its parameters carry the accumulated 'tried' list.
// No other state is needed.
const (
	// Only a launch that Odea chose (a level was asked, nothing imposed) is retried on another subscription.
	ChoiceOdea = "odea"
	// An older action without the field counts as requester, so it is never retried.
	ChoiceRequester = "requester"
)

func LaunchChoice(tool, model, effort string, accountGiven bool) string {
	if strings.TrimSpace(tool) != "" || strings.TrimSpace(model) != "" ||
		strings.TrimSpace(effort) != "" || accountGiven {
		return ChoiceRequester
	}
	return ChoiceOdea
}

// Each field stays raw: a value of the wrong type is lost alone, never with the rest.
type chainParams struct {
	Choice   json.RawMessage `json:"choice"`
	Model    json.RawMessage `json:"model"`
	Refusals json.RawMessage `json:"refusals"`
	Tool     json.RawMessage `json:"tool"`
	Tried    json.RawMessage `json:"tried"`
}

func readChainParams(params []byte) chainParams {
	var p chainParams
	if err := json.Unmarshal(params, &p); err != nil {
		return chainParams{}
	}
	return p
}

func rawValue[T any](raw json.RawMessage) T {
	var value T
	if err := json.Unmarshal(raw, &value); err != nil {
		var zero T
		return zero
	}
	return value
}

func ChoiceOfParams(params []byte) string {
	if rawValue[string](readChainParams(params).Choice) == ChoiceOdea {
		return ChoiceOdea
	}
	return ChoiceRequester
}

func RetryableFirstTurnFailure(kind apiv3.TurnFailureKind, choice string) bool {
	if choice != ChoiceOdea {
		return false
	}
	switch kind {
	case apiv3.TurnFailureQuota, apiv3.TurnFailureModelGone, apiv3.TurnFailureNetwork, apiv3.TurnFailureSignIn, apiv3.TurnFailureCredential:
		return true
	}
	return false
}

// Some tools never record a token request, so the age is the backstop (#1007 C).
const ChainAliveMaxAge = 10 * time.Minute

// One single definition, shared by the 409, the relay's ChainRunning and the duplicate-relaunch rule's NeverWorked (#1007).
func FirstTurnOver(wroteMessage bool, tokenRequests int64) bool {
	return wroteMessage || tokenRequests > 0
}

func ChainAlive(firstTurnOver bool, startedAt, now time.Time) bool {
	if firstTurnOver {
		return false
	}
	return now.Sub(startedAt) < ChainAliveMaxAge
}

func ChainRetryTargetAllowed(accountID *int64, tried []TriedAttempt) bool {
	if accountID == nil || *accountID <= 0 {
		return false
	}
	return !TriedExcludes(tried, *accountID, "")
}

func NoChainCandidateLeft(role string) *Refusal {
	roleText := strings.TrimSpace(role)
	if roleText == "" {
		roleText = "this role"
	}
	return Conflict(
		apiv3.CodeNoChainCandidate,
		fmt.Sprintf("No subscription left to try for %s: every candidate was refused or already tried.", roleText),
		"The failure is reported in the thread; launch again with an explicit tool, model or account.",
	)
}

func ChainBusyRefusal(act Action, role string) *Refusal {
	tool, model := ParamsToolModel(act.Parameters)
	what := strings.TrimSpace(tool)
	if m := strings.TrimSpace(model); m != "" {
		if what != "" {
			what += "/" + m
		} else {
			what = m
		}
	}
	roleText := strings.TrimSpace(role)
	if roleText == "" {
		roleText = "this role"
	}
	why := fmt.Sprintf("Odea is already trying to launch %s in this thread (launch #%d", roleText, act.ID)
	if what != "" {
		why += " on " + what
	}
	why += ")."
	return PreFlightRequired(
		apiv3.CodeLaunchChainRunning,
		why,
		"Wait for the single answer in the thread; retry with --confirm-running (confirm_running=true) to launch anyway.",
	)
}

func ParamsToolModel(params []byte) (string, string) {
	p := readChainParams(params)
	return rawValue[string](p.Tool), rawValue[string](p.Model)
}

// After model_gone the account still works, so another model of it may be tried; an empty model excludes the whole account.
type TriedAttempt = apiv3.LaunchTriedAttempt

func TriedOfParams(params []byte) []TriedAttempt {
	var out []TriedAttempt
	for _, raw := range rawValue[[]json.RawMessage](readChainParams(params).Tried) {
		var entry struct {
			Account json.RawMessage `json:"account"`
			Model   json.RawMessage `json:"model"`
		}
		if err := json.Unmarshal(raw, &entry); err != nil {
			continue
		}
		// A JSON number may carry decimals: the account is its whole part.
		if acc := rawValue[float64](entry.Account); acc > 0 {
			out = append(out, TriedAttempt{Account: int64(acc), Model: rawValue[string](entry.Model)})
		}
	}
	return out
}

func AppendTried(tried []TriedAttempt, accountID int64, model string, modelGone bool) []TriedAttempt {
	attempt := TriedAttempt{Account: accountID}
	if modelGone {
		attempt.Model = model
	}
	return append(tried, attempt)
}

func TriedExcludes(tried []TriedAttempt, accountID int64, model string) bool {
	for _, t := range tried {
		if t.Account != accountID {
			continue
		}
		if t.Model == "" || t.Model == model {
			return true
		}
	}
	return false
}

func FilterAccountsForTried(accounts []ToolAccount, tried []TriedAttempt) []ToolAccount {
	if len(tried) == 0 {
		return accounts
	}
	drop := make(map[int64]bool)
	for _, t := range tried {
		if t.Model == "" {
			drop[t.Account] = true
		}
	}
	if len(drop) == 0 {
		return accounts
	}
	out := make([]ToolAccount, 0, len(accounts))
	for _, a := range accounts {
		if !drop[a.ID] {
			out = append(out, a)
		}
	}
	return out
}

func FilterInstallationsForTried(installations []Installation, tried []TriedAttempt) []Installation {
	if len(tried) == 0 {
		return installations
	}
	dropAcc := make(map[int64]bool)
	dropModel := make(map[int64]map[string]bool)
	for _, t := range tried {
		if t.Model == "" {
			dropAcc[t.Account] = true
		} else {
			if dropModel[t.Account] == nil {
				dropModel[t.Account] = make(map[string]bool)
			}
			dropModel[t.Account][modelKey(t.Model)] = true
		}
	}
	if len(dropAcc) == 0 && len(dropModel) == 0 {
		return installations
	}
	out := make([]Installation, 0, len(installations))
	for _, inst := range installations {
		cp := inst
		cp.Accounts = filterInstallationAccounts(inst.Accounts, dropAcc, dropModel)
		if len(inst.Accounts) > 0 && len(cp.Accounts) == 0 {
			continue
		}
		if len(inst.Accounts) == 0 && inst.ToolAccountID != nil && dropAcc[*inst.ToolAccountID] {
			continue
		}
		if cp.ToolAccountID != nil && dropAcc[*cp.ToolAccountID] && len(cp.Accounts) > 0 {
			id := cp.Accounts[0].ToolAccountID
			cp.ToolAccountID = &id
		}
		out = append(out, cp)
	}
	return out
}

func filterInstallationAccounts(ias []InstallationAccount, dropAcc map[int64]bool, dropModel map[int64]map[string]bool) []InstallationAccount {
	if len(ias) == 0 {
		return ias
	}
	out := make([]InstallationAccount, 0, len(ias))
	for _, ia := range ias {
		if dropAcc[ia.ToolAccountID] {
			continue
		}
		cp := ia
		if models := dropModel[ia.ToolAccountID]; len(models) > 0 && len(ia.Models) > 0 {
			cp.Models = filterDeclaredModels(ia.Models, models)
		}
		out = append(out, cp)
	}
	return out
}

func modelKey(modelID string) string {
	return strings.ReplaceAll(CanonicalModelID(BareModelID(modelID)), ".", "-")
}

func filterDeclaredModels(raw []byte, drop map[string]bool) []byte {
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		return raw
	}
	kept := make([]string, 0, len(list))
	for _, m := range list {
		if !drop[modelKey(m)] {
			kept = append(kept, m)
		}
	}
	if len(kept) == len(list) {
		return raw
	}
	out, err := json.Marshal(kept)
	if err != nil {
		return raw
	}
	return out
}

// An account that exists but no installation of this machine uses is not a candidate (#1007).
func FilterModelsForTried(models []AvailableModel, accounts []ToolAccount, installations []Installation, tried []TriedAttempt) []AvailableModel {
	if len(tried) == 0 || len(models) == 0 {
		return models
	}
	triedAcc := make(map[int64]bool)
	triedModel := make(map[int64]map[string]bool)
	for _, t := range tried {
		if t.Model == "" {
			triedAcc[t.Account] = true
		} else {
			if triedModel[t.Account] == nil {
				triedModel[t.Account] = make(map[string]bool)
			}
			triedModel[t.Account][modelKey(t.Model)] = true
		}
	}
	accByID := make(map[int64]ToolAccount, len(accounts))
	for _, a := range accounts {
		accByID[a.ID] = a
	}
	out := make([]AvailableModel, 0, len(models))
	for _, m := range models {
		if modelServableOnMachine(m, installations, accByID, triedModel) {
			out = append(out, m)
		}
	}
	return out
}

func modelServableOnMachine(m AvailableModel, installations []Installation, accByID map[int64]ToolAccount, triedModel map[int64]map[string]bool) bool {
	prov := strings.ToLower(strings.TrimSpace(m.Account))
	tool := strings.ToLower(strings.TrimSpace(m.Tool))
	for _, inst := range installations {
		if strings.ToLower(strings.TrimSpace(inst.Tool)) != tool {
			continue
		}
		if len(inst.Accounts) == 0 {
			if inst.ToolAccountID == nil {
				continue
			}
			a, ok := accByID[*inst.ToolAccountID]
			if !ok || strings.ToLower(strings.TrimSpace(a.Provider)) != prov {
				continue
			}
			if m.ToolAccountID > 0 && a.ID != m.ToolAccountID {
				continue
			}
			if models := triedModel[a.ID]; models != nil && models[modelKey(m.ID)] {
				continue
			}
			return true
		}
		for _, ia := range inst.Accounts {
			a, ok := accByID[ia.ToolAccountID]
			if !ok || strings.ToLower(strings.TrimSpace(a.Provider)) != prov {
				continue
			}
			if m.ToolAccountID > 0 && a.ID != m.ToolAccountID {
				continue
			}
			if models := triedModel[a.ID]; models != nil && models[modelKey(m.ID)] {
				continue
			}
			if len(ia.Models) > 0 && !declaresModel(ia.Models, m.ID) {
				continue
			}
			return true
		}
	}
	return false
}

func declaresModel(raw []byte, modelID string) bool {
	var list []string
	if err := json.Unmarshal(raw, &list); err != nil {
		return true // unreadable list: do not drop the model on a guess
	}
	key := modelKey(modelID)
	for _, m := range list {
		if modelKey(m) == key {
			return true
		}
	}
	return false
}

type RefusalEntry = apiv3.LaunchRefusalEntry

func RefusalsOfParams(params []byte) []RefusalEntry {
	var out []RefusalEntry
	for _, raw := range rawValue[[]json.RawMessage](readChainParams(params).Refusals) {
		var entry struct {
			Cause    json.RawMessage `json:"cause"`
			Label    json.RawMessage `json:"label"`
			Provider json.RawMessage `json:"provider"`
		}
		if err := json.Unmarshal(raw, &entry); err != nil {
			continue
		}
		prov, label := rawValue[string](entry.Provider), rawValue[string](entry.Label)
		if prov != "" || label != "" {
			out = append(out, RefusalEntry{Provider: prov, Label: label, Cause: rawValue[string](entry.Cause)})
		}
	}
	return out
}

func AppendRefusal(list []RefusalEntry, provider, label, cause string) []RefusalEntry {
	return append(list, RefusalEntry{Provider: strings.TrimSpace(provider), Label: strings.TrimSpace(label), Cause: strings.TrimSpace(cause)})
}

func FormatRefusalList(list []RefusalEntry) string {
	parts := make([]string, 0, len(list))
	for _, r := range list {
		name := r.Label
		if name == "" {
			name = r.Provider
		}
		part := name + " refused"
		if r.Cause != "" {
			part += ": " + r.Cause
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, ", ")
}

func FormatChainStart(currentProvider string, list []RefusalEntry) string {
	s := "started with " + strings.TrimSpace(currentProvider)
	if formatted := FormatRefusalList(list); formatted != "" {
		s += "; " + formatted
	}
	return s
}
