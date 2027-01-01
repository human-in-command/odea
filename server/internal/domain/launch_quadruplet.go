package domain

import (
	"encoding/json"
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

const maxAvailableModelsInMessage = 25

// A model identifier only exists within a tool's catalog on the target machine:
// omitting the tool would mean guessing which tool owns the model.
func CheckModelRequiresTool(tool, model string) *Refusal {
	if IsToolOwnPick(model) {
		return nil
	}
	t := strings.TrimSpace(tool)
	if t != "" && !strings.EqualFold(t, "auto") {
		return nil
	}
	return InvalidInput(
		apiv3.CodeInvalidField,
		fmt.Sprintf("Model %q requires --tool: specify which tool must run it.", strings.TrimSpace(model)),
		"Add --tool <tool> alongside --model, or drop --model and give --level <level> to let Odea choose.",
		apiv3.FieldProblem{Name: "tool", Problem: "required when model is specified"},
	)
}

func ExtractDeclaredModelIDs(rawCaps []byte) []string {
	if len(rawCaps) == 0 {
		return nil
	}
	var capDoc struct {
		Models json.RawMessage `json:"models"`
	}
	if json.Unmarshal(rawCaps, &capDoc) != nil || len(capDoc.Models) == 0 {
		return nil
	}
	return ExtractDeclaredModelIDsFromArray(capDoc.Models)
}

func ExtractDeclaredModelIDsFromArray(rawArray []byte) []string {
	if len(rawArray) == 0 {
		return nil
	}
	var list []json.RawMessage
	if json.Unmarshal(rawArray, &list) != nil || len(list) == 0 {
		return nil
	}
	out := make([]string, 0, len(list))
	for _, raw := range list {
		var s string
		if json.Unmarshal(raw, &s) == nil {
			if id := strings.TrimSpace(s); id != "" {
				out = append(out, id)
			}
			continue
		}
		var obj struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(raw, &obj) == nil {
			if id := strings.TrimSpace(obj.ID); id != "" {
				out = append(out, id)
			}
		}
	}
	return out
}

func InstallationDeclaresCatalog(inst Installation) bool {
	for _, ia := range inst.Accounts {
		if len(ExtractDeclaredModelIDsFromArray(ia.Models)) > 0 {
			return true
		}
	}
	// Raw, as `"models": null` declares a catalog and an absent key does not.
	var doc struct {
		Models json.RawMessage `json:"models"`
	}
	apiv3.DecodeObject(inst.Capabilities, &doc)
	var list []json.RawMessage
	return len(doc.Models) > 0 && json.Unmarshal(doc.Models, &list) == nil
}

func installationAccountModelsComplete(inst Installation) bool {
	if len(inst.Accounts) == 0 {
		return false
	}
	anyWithModels := false
	allWithModels := true
	for _, ia := range inst.Accounts {
		if len(ExtractDeclaredModelIDsFromArray(ia.Models)) > 0 {
			anyWithModels = true
		} else {
			allWithModels = false
		}
	}
	if !anyWithModels {
		return false
	}
	return allWithModels && ParallelAccountsOfInstallation(inst) == ParallelAccountsYes
}

func InstallationAvailableModels(inst Installation) []string {
	var rawIDs []string
	if installationAccountModelsComplete(inst) {
		for _, ia := range inst.Accounts {
			rawIDs = append(rawIDs, ExtractDeclaredModelIDsFromArray(ia.Models)...)
		}
	} else {
		rawIDs = append(rawIDs, ExtractDeclaredModelIDs(inst.Capabilities)...)
		for _, ia := range inst.Accounts {
			rawIDs = append(rawIDs, ExtractDeclaredModelIDsFromArray(ia.Models)...)
		}
	}
	seen := make(map[string]bool, len(rawIDs))
	out := make([]string, 0, len(rawIDs))
	for _, id := range rawIDs {
		if IsToolOwnPick(id) {
			continue
		}
		low := strings.ToLower(strings.TrimSpace(id))
		if low == "" || seen[low] {
			continue
		}
		seen[low] = true
		out = append(out, id)
	}
	return out
}

func MatchInstallationModel(inst Installation, modelID string) (string, bool) {
	return matchModelIDInList(InstallationAvailableModels(inst), modelID)
}

func modelProviderPrefix(modelID string) string {
	trimmed := strings.TrimSpace(modelID)
	prefix, _, ok := strings.Cut(trimmed, "/")
	if !ok {
		return ""
	}
	p := strings.ToLower(strings.TrimSpace(prefix))
	if p == "" || strings.HasPrefix(p, "account:") {
		return ""
	}
	return p
}

func matchModelIDExact(ids []string, modelID string) (string, bool) {
	low := strings.ToLower(strings.TrimSpace(modelID))
	if low == "" {
		return "", false
	}
	for _, id := range ids {
		if strings.ToLower(strings.TrimSpace(id)) == low {
			return id, true
		}
	}
	return "", false
}

func matchModelIDInList(ids []string, modelID string) (string, bool) {
	low := strings.ToLower(strings.TrimSpace(modelID))
	if len(ids) == 0 || low == "" {
		return "", false
	}
	if exact, ok := matchModelIDExact(ids, modelID); ok {
		return exact, true
	}
	// A qualified prefix is binding: never resolve to another provider's entry.
	reqPrefix := ""
	if reqSlash := strings.IndexByte(low, '/'); reqSlash > 0 {
		reqPrefix = low[:reqSlash]
	}
	declared := make(DeclaredNames, len(ids))
	for _, id := range ids {
		if hasRequiredModelPrefix(strings.ToLower(strings.TrimSpace(id)), reqPrefix) {
			declared.Add(id)
		}
	}
	return declared.Match(modelID, "", nil)
}

func hasRequiredModelPrefix(idLow, reqPrefix string) bool {
	if reqPrefix == "" {
		return true
	}
	idSlash := strings.IndexByte(idLow, '/')
	return idSlash > 0 && idLow[:idSlash] == reqPrefix
}

func ModelNotInToolCatalogRefusal(machineName, tool, modelID string, available []string) *Refusal {
	var why, whatToDo string
	if len(available) > 0 {
		shown := available
		tail := ""
		if len(shown) > maxAvailableModelsInMessage {
			tail = fmt.Sprintf(" (+%d more)", len(shown)-maxAvailableModelsInMessage)
			shown = shown[:maxAvailableModelsInMessage]
		}
		availText := strings.Join(shown, ", ") + tail
		why = fmt.Sprintf("model %s is not in tool %s catalog on machine %s (available: %s)", modelID, tool, machineName, availText)
		whatToDo = fmt.Sprintf("Choose one of the available models for %s on %s: %s, or omit 'model' for automatic selection.", tool, machineName, availText)
	} else {
		why = fmt.Sprintf("model %s is not in tool %s catalog on machine %s (no available models declared)", modelID, tool, machineName)
		whatToDo = fmt.Sprintf("Verify the models declared by %s on %s, or omit 'model' for automatic selection.", tool, machineName)
	}
	ref := InvalidInput(
		apiv3.CodeInvalidField,
		why,
		whatToDo,
		apiv3.FieldProblem{Name: "model", Problem: "not in tool catalog"},
	)
	if len(available) > 0 {
		ref = ref.WithLaunchDetails(apiv3.LaunchRefusalDetails{AvailableModels: available})
	}
	return ref
}

func ModelNotServedByAccountRefusal(machineName, tool, modelID string) *Refusal {
	return InvalidInput(
		apiv3.CodeInvalidField,
		fmt.Sprintf("model %s is offered by tool %s on machine %s, but none of your accounts serves it", modelID, tool, machineName),
		fmt.Sprintf("Declare your subscription for %s on %s on the Machines screen, or choose a model one of your accounts serves, or omit 'model' for automatic selection.", tool, machineName),
		apiv3.FieldProblem{Name: "model", Problem: "no account serves this model"},
	)
}
