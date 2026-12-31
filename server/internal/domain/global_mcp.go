package domain

import (
	"fmt"
	"slices"
	"strings"

	"odea/shared/apiv3"
)

const MaxGlobalMCPNameLen = apiv3.MaxGlobalMCPNameLen

// The server stores only server names, never a URL.
func NormalizeGlobalMCPName(raw string) (string, *Refusal) {
	name, problem := apiv3.ValidateGlobalMCPName(raw)
	switch problem {
	case apiv3.GlobalMCPNameEmptyOrTooLong:
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Global MCP server name must be between 1 and %d characters.", MaxGlobalMCPNameLen),
			"Provide the MCP server name only.",
			apiv3.FieldProblem{Name: "key", Problem: "must be a valid global MCP server name"},
		)
	case apiv3.GlobalMCPNameURL:
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"Global MCP server entry must be a server name, never a URL.",
			"Provide the MCP server name only.",
			apiv3.FieldProblem{Name: "key", Problem: "must be a server name, not a URL"},
		)
	case apiv3.GlobalMCPNameControlCharacter:
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			"Global MCP server name must not contain control characters.",
			"Provide the MCP server name only.",
			apiv3.FieldProblem{Name: "key", Problem: "must not contain control characters"},
		)
	}
	return name, nil
}

func NormalizeGlobalMCPNameList(raw []string) ([]string, *Refusal) {
	out := make([]string, 0, len(raw))
	seen := make(map[string]bool, len(raw))
	for _, item := range raw {
		name, ref := NormalizeGlobalMCPName(item)
		if ref != nil {
			return nil, ref
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		out = append(out, name)
	}
	slices.Sort(out)
	return out, nil
}

func stringSet(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, it := range items {
		if s := strings.TrimSpace(it); s != "" {
			out[s] = true
		}
	}
	return out
}

func sortedSetKeys(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for k := range set {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func willBeRefusedOnAuditEnable(key, state string, detectedNames, localAllowed []string) []string {
	allowed := stringSet(localAllowed)
	if state == "confirmed" {
		allowed[key] = true
	}
	refused := make([]string, 0, len(detectedNames))
	seen := make(map[string]bool, len(detectedNames))
	for _, raw := range detectedNames {
		name := strings.TrimSpace(raw)
		if name == "" || seen[name] || allowed[name] {
			continue
		}
		seen[name] = true
		refused = append(refused, name)
	}
	slices.Sort(refused)
	return refused
}

// It is never stored and never on the wire.
const GlobalMCPChoiceRemoved = "removed"

func CheckGlobalMCPChoice(
	key, state string,
	confirm bool,
	existingChoices map[string]string,
	detectedNames, localAllowed []string,
	fileAuditOn bool,
) (string, *Refusal) {
	name, ref := NormalizeGlobalMCPName(key)
	if ref != nil {
		return "", ref
	}
	if state == GlobalMCPChoiceRemoved {
		return name, globalMCPRemovalRefusal(name, confirm, existingChoices, detectedNames, fileAuditOn)
	}
	detectedSet := stringSet(detectedNames)
	isDetected := detectedSet[name]
	_, existsInDB := existingChoices[name]

	if state == "confirmed" && !isDetected {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Global MCP server %q is not detected on this machine.", name),
			"Only global MCP servers currently reported by the machine can be allowed.",
			apiv3.FieldProblem{Name: "key", Problem: "not detected on this machine"},
		)
	}
	if state == "excluded" && !isDetected && !existsInDB {
		return "", InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Global MCP server %q is not detected on this machine.", name),
			"Create decisions only for global MCP servers reported by the machine, or exclude an existing decision.",
			apiv3.FieldProblem{Name: "key", Problem: "not detected on this machine"},
		)
	}

	auditRuns := len(existingChoices) > 0 || fileAuditOn
	if !auditRuns {
		if !confirm {
			refused := willBeRefusedOnAuditEnable(name, state, detectedNames, localAllowed)
			return "", firstGlobalMCPAuditRefusal(name, state, refused)
		}
		return name, nil
	}

	if state == "confirmed" && !confirm {
		return "", PreFlightRequired(
			apiv3.CodeConfirmationRequired,
			fmt.Sprintf("Allowing global MCP server %q permits it to run in every session on this machine.", name),
			"Retry with confirm=true to allow this global MCP server across all sessions on this machine.",
		)
	}
	return name, nil
}

func globalMCPRemovalRefusal(key string, confirm bool, existingChoices map[string]string, detectedNames []string, fileAuditOn bool) *Refusal {
	if _, ok := existingChoices[key]; !ok || len(existingChoices) != 1 || fileAuditOn || confirm {
		return nil
	}
	var opened []string
	seen := make(map[string]bool, len(detectedNames))
	for _, raw := range detectedNames {
		name := strings.TrimSpace(raw)
		if name == "" || seen[name] || existingChoices[name] == "confirmed" {
			continue
		}
		seen[name] = true
		opened = append(opened, name)
	}
	slices.Sort(opened)
	why := "Removing the last global MCP decision turns the machine's allowlist audit off: every detected global MCP server will run in every session on this machine."
	if len(opened) > 0 {
		why = fmt.Sprintf("Removing the last global MCP decision turns the machine's allowlist audit off: these detected global MCP servers will become allowed in every session: %s.", strings.Join(opened, ", "))
	}
	return PreFlightRequired(
		apiv3.CodeConfirmationRequired,
		why,
		"Retry with confirm=true to remove the last decision and turn the machine's global MCP audit off.",
	).WithDetail("allowed_global_mcps", opened)
}

func firstGlobalMCPAuditRefusal(name, state string, refused []string) *Refusal {
	var why string
	switch {
	case len(refused) > 0 && state == "confirmed":
		why = fmt.Sprintf(
			"Turning on the global MCP allowlist on this machine will allow %q in every session and refuse the other detected global MCP servers: %s.",
			name, strings.Join(refused, ", "),
		)
	case len(refused) > 0:
		why = fmt.Sprintf(
			"Turning on the global MCP allowlist on this machine activates auditing for every session and will refuse these detected global MCP servers: %s.",
			strings.Join(refused, ", "),
		)
	case state == "confirmed":
		why = fmt.Sprintf(
			"Turning on the global MCP allowlist on this machine will allow %q in every session; no other detected global MCP server will be refused now, and any future undecided server will be refused until allowed.",
			name,
		)
	default:
		why = "Turning on the global MCP allowlist on this machine activates auditing for every session; no other detected global MCP server will be refused now, and any future undecided server will be refused until allowed."
	}
	return PreFlightRequired(
		apiv3.CodeConfirmationRequired,
		why,
		"Review the detected servers that will be refused and retry with confirm=true to activate the machine's global MCP allowlist.",
	).WithDetail("refused_global_mcps", refused)
}

func BuildMachineGlobalMCPView(
	detectedByTool map[string][]string,
	choices map[string]string,
	localAllowed *[]string,
) ([]apiv3.MachineGlobalMCP, apiv3.MachineGlobalMCPPolicy) {
	policy := apiv3.MachineGlobalMCPPolicy{
		ServerAudit: len(choices) > 0,
		FileAudit:   localAllowed != nil,
	}
	toolsByMCP := indexGlobalMCPTools(detectedByTool)
	fileSet := make(map[string]bool)
	if localAllowed != nil {
		for _, raw := range *localAllowed {
			if name := strings.TrimSpace(raw); name != "" {
				fileSet[name] = true
			}
		}
	}

	visible := make(map[string]bool)
	for name := range toolsByMCP {
		visible[name] = true
	}
	for name := range fileSet {
		visible[name] = true
	}
	// Every decision stays listed, even for a vanished server, so it can be removed.
	for name := range choices {
		visible[name] = true
	}

	names := sortedSetKeys(visible)
	out := make([]apiv3.MachineGlobalMCP, 0, len(names))
	for _, name := range names {
		tools := sortedSetKeys(toolsByMCP[name])
		detected := len(tools) > 0
		st := apiv3.ToolAccountState("detected")
		if cs := choices[name]; cs == "confirmed" || cs == "excluded" {
			st = apiv3.ToolAccountState(cs)
		}
		allowedByFile := fileSet[name]
		effective := allowedByFile || st == "confirmed"
		missing := !detected && (st == "confirmed" || allowedByFile)
		out = append(out, apiv3.MachineGlobalMCP{
			Name:             name,
			Tools:            tools,
			State:            st,
			Detected:         detected,
			AllowedByFile:    allowedByFile,
			EffectiveAllowed: effective,
			Missing:          missing,
		})
	}
	return out, policy
}

func indexGlobalMCPTools(detectedByTool map[string][]string) map[string]map[string]bool {
	toolsByMCP := make(map[string]map[string]bool)
	for tool, names := range detectedByTool {
		for _, raw := range names {
			name := strings.TrimSpace(raw)
			if name == "" {
				continue
			}
			if toolsByMCP[name] == nil {
				toolsByMCP[name] = make(map[string]bool)
			}
			toolsByMCP[name][tool] = true
		}
	}
	return toolsByMCP
}
