package connector

// What the SERVICE knows about its tools — its PATH is not the terminal's
// (in a beta test: `odea etat` said nothing about the tools, only the
// service log proved Claude was confirmed). Served by the `tools` signal of
// the local socket; read by `odea etat` (with the gaps with the terminal)
// and by the final check of `odea installer` (spawn / terminate: yes or no,
// why, what to do).

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"odea/connector/internal/contract"
	"odea/shared/apiv3"
	"odea/shared/toolcompat"
)

// ToolSignal: the name of the local socket signal.
const ToolSignal = contract.SignalTools

// ToolCapabilityView is the status of a tool capability in ToolView.
type ToolCapabilityView struct {
	Yes    bool   `json:"yes"`
	Kind   string `json:"kind"`
	Reason string `json:"reason,omitempty"`
}

// ToolView describes a tool as reported by the local service `tools` signal.
type ToolView struct {
	Tool             string                  `json:"tool"`
	Executable       *string                 `json:"executable"`
	State            string                  `json:"state"`
	Installed        bool                    `json:"installed"`
	CanLaunch        *bool                   `json:"can_launch,omitempty"`
	Binary           *string                 `json:"binary"`
	ConfiguredBinary *string                 `json:"configured_binary"`
	Version          *string                 `json:"version"`
	Compatibility    *contract.Compatibility `json:"compatibility"`
	Launch           ToolCapabilityView      `json:"launch"`
	Terminate        ToolCapabilityView      `json:"terminate"`
}

func capabilityView(e contract.State) ToolCapabilityView {
	switch x := e.(type) {
	case contract.Yes:
		return ToolCapabilityView{Yes: true, Kind: "yes"}
	case contract.No:
		kind := string(apiv3.NormalizeCapabilityAbsenceKind(string(x.Kind)))
		if kind == "" {
			kind = string(apiv3.CapabilityUnsupported)
		}
		return ToolCapabilityView{Yes: false, Kind: kind, Reason: x.Reason}
	}
	return ToolCapabilityView{Yes: false, Kind: string(apiv3.CapabilityUnsupported), Reason: "capability not supported by the tool"}
}

// ToolsView: one object per installed or chosen tool.
func (c *Connector) ToolsView() []ToolView {
	out := []ToolView{}
	for _, o := range c.Tools {
		n := o.Name()
		c.mu.Lock()
		inst, currentState := c.installations[n], c.states[n]
		c.mu.Unlock()
		if currentState == "" {
			currentState = "detected"
		}
		if inst == nil && currentState == "detected" {
			continue
		}
		var bin, ver, exe *string
		var compat *contract.Compatibility
		if inst != nil {
			bin, ver = textOrNonePtr(inst.Binary), textOrNonePtr(inst.Version)
			compat = compatibilityView(o, inst)
		}
		if e, ok := o.(contract.ExecutableName); ok {
			s := e.ExecutableName()
			exe = &s
		}
		caps := c.InstallationCapabilities(n)
		_, canLaunch := o.(contract.Launches)
		out = append(out, ToolView{
			Tool:             n,
			Executable:       exe,
			State:            currentState,
			Installed:        inst != nil,
			CanLaunch:        ptrBool(canLaunch),
			Binary:           bin,
			ConfiguredBinary: textOrNonePtr(ConfiguredBinary(c.Conf, n)),
			Version:          ver,
			Compatibility:    compat,
			Launch:           capabilityView(caps[CapLaunch]),
			Terminate:        capabilityView(caps[CapTerminate]),
		})
	}
	return out
}

// DecisionSentence: what a person reads for an owner's tool-decision reason.
// The code is for machines (Odea reads it on the wire); a person or an agent
// reading the terminal gets the sentence (#971).
func DecisionSentence(reason string) string {
	switch reason {
	case ToConfirm:
		return "tool detected, waiting for its owner's confirmation in Odea's Machines view"
	case IsExcluded:
		return "tool excluded by its owner in Odea's Machines view"
	}
	return reason
}

// action: what to do, depending on the reason of a missing capability.
func action(tool, reason string) string {
	switch {
	case strings.Contains(reason, "not found") || strings.Contains(reason, "introuvable"):
		return fmt.Sprintf("odea install --review (writes the path), or tools.%s.binary in ~/.odea/config.json, then restart the service", tool)
	case reason == ToConfirm:
		return fmt.Sprintf("Odea's Machines view: only the owner can confirm %s (Use button)", tool)
	case reason == IsExcluded:
		return fmt.Sprintf("Odea's Machines view: only the owner can include %s again (Use button)", tool)
	}
	return ""
}

func capabilityLine(name string, v ToolCapabilityView, tool string) string {
	if v.Yes {
		return name + ": yes"
	}
	l := name + ": no — " + DecisionSentence(v.Reason)
	if g := action(tool, v.Reason); g != "" {
		l += " → " + g
	}
	return l
}

func formatToolHead(t ToolView) (head, ver, bin string) {
	head = t.Tool
	if t.Version != nil && *t.Version != "" {
		ver = *t.Version
		head += " " + ver
	}
	head += " (" + t.State + ")"
	if t.Binary != nil && *t.Binary != "" {
		bin = *t.Binary
		head += ": " + bin
		if t.ConfiguredBinary != nil && *t.ConfiguredBinary == bin {
			head += " (config.json)"
		}
	} else {
		head += ": binary not found by the service"
	}
	return head, ver, bin
}

// ToolLines: `odea status`. `terminal(exe)`: what the PATH of this
// terminal finds ("": nothing), to tell the gap with the service.
func ToolLines(view []ToolView, terminal func(exe string) string) []string {
	if len(view) == 0 {
		return []string{"tools: no tool detected by the service"}
	}
	var out []string
	for _, t := range view {
		head, ver, bin := formatToolHead(t)
		out = append(out, "tool "+head)
		if t.Launch.Yes && t.Terminate.Yes {
			out = append(out, "  spawn: yes · terminate: yes")
		} else {
			out = append(out, "  "+capabilityLine("spawn", t.Launch, t.Tool), "  "+capabilityLine("terminate", t.Terminate, t.Tool))
		}
		if warn := compatibilityWarning(t.Compatibility, ver); warn != "" {
			out = append(out, "  "+warn)
		}
		if t.Executable != nil && *t.Executable != "" && terminal != nil {
			exe := *t.Executable
			if found := terminal(exe); found != "" && found != bin {
				what := "the service does not"
				if bin != "" {
					what = "the service uses " + bin
				}
				out = append(out, fmt.Sprintf("  mismatch: this terminal finds %s at %s, %s → odea install --review (writes the path), or tools.%s.binary in ~/.odea/config.json", exe, found, what, t.Tool))
			}
		}
	}
	return out
}

func compatibilityWarning(comp *contract.Compatibility, version string) string {
	if comp == nil {
		return ""
	}
	bounds := formatTestedRange(comp.TestedRange)
	if bounds == "" {
		return ""
	}
	switch comp.Status {
	case toolcompat.StatusBelowMin:
		return fmt.Sprintf("warning: version %s is below tested range (%s) — execution is not blocked", version, bounds)
	case toolcompat.StatusAboveMax:
		return fmt.Sprintf("warning: version %s is above tested range (%s) — execution is not blocked", version, bounds)
	case toolcompat.StatusUnknown:
		if version == "" {
			return ""
		}
		return fmt.Sprintf("warning: version %q compatibility is unknown (tested %s)", version, bounds)
	default:
		return ""
	}
}

func formatTestedRange(r contract.TestedRangePayload) string {
	switch {
	case r.Min != "" && r.Max != "":
		return r.Min + ".." + r.Max
	case r.Min != "":
		return ">=" + r.Min
	case r.Max != "":
		return "<=" + r.Max
	default:
		return ""
	}
}

// VerifyCapabilities: the final check of the installation, for the selected
// tools: true if each one spawns and terminates; one line per tool (with the
// reason and the action when that is not the case).
func VerifyCapabilities(view []ToolView, retained map[string]bool) (bool, []string) {
	seenSet := map[string]*ToolView{}
	for i := range view {
		seenSet[view[i].Tool] = &view[i]
	}
	var names []string
	for n := range retained {
		if retained[n] {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	ok := true
	var out []string
	for _, n := range names {
		t := seenSet[n]
		if t == nil {
			ok = false
			out = append(out, n+": not seen by the service (re-run odea install, then odea status)")
			continue
		}
		if t.CanLaunch != nil && !*t.CanLaunch {
			out = append(out, n+": observation only (does not spawn remotely)")
			continue
		}
		if t.Launch.Yes && t.Terminate.Yes {
			out = append(out, n+": spawn yes, terminate yes")
			continue
		}
		ok = false
		l := n + ":"
		for _, c := range []struct {
			name string
			v    ToolCapabilityView
		}{{"spawn", t.Launch}, {"terminate", t.Terminate}} {
			if c.v.Yes {
				l += " " + c.name + " yes;"
				continue
			}
			l += " " + c.name + " no (" + DecisionSentence(c.v.Reason) + ")"
			if g := action(n, c.v.Reason); g != "" && c.name == "spawn" {
				l += " → " + g
			}
			l += ";"
		}
		out = append(out, strings.TrimSuffix(l, ";"))
	}
	return ok, out
}

// ToolsFromResponse decodes the service's tool entries from a JSON-decoded socket response.
func ToolsFromResponse(v any) []ToolView {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	var out []ToolView
	if json.Unmarshal(b, &out) != nil {
		return nil
	}
	return out
}
