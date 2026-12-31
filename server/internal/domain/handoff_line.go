package domain

import (
	"encoding/json"
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

// In characters.
const HandoffReasonMax = 120

// Handoff lifecycle stages emitted as passive thread system lines.
// A completed takeover omits "stage" for backward compatibility with older rows.
const (
	HandoffLineStageNoteDeposited   = "note_deposited"
	HandoffLineStageLaunchRequested = "launch_requested"
)

// CheckHandoffReason refuses a handoff asked by a session without a reason.
// The refusal carries the command to run, with the options already given.
func CheckHandoffReason(actor Actor, session, tool, model, effort, level string, approvedBy int64, reason string) error {
	if actor.Kind != ActorSession || strings.TrimSpace(reason) != "" {
		return nil
	}
	command := "odea handoff " + session
	for _, o := range [][2]string{{"--tool", tool}, {"--model", model}, {"--effort", effort}, {"--level", level}} {
		if v := strings.TrimSpace(o[1]); v != "" {
			command += " " + o[0] + " " + v
		}
	}
	if approvedBy > 0 {
		command += fmt.Sprintf(" --approved-by %d", approvedBy)
	}
	return Conflict(
		apiv3.CodeReasonRequired,
		"A handoff says why it happens: those who read the thread see it.",
		"Run: "+command+` --reason "why, in a few words"`,
	)
}

type HandoffSetup struct {
	Tool   string
	Model  string
	Effort string
}

// HandoffEventData builds the detail of the handoff line of a thread: what
// started the handoff, what changes, and the reason. What is not known is
// left out. The caller adds the stage, the predecessor and the successor.
func HandoffEventData(h Handoff, requester string, before, after HandoffSetup, creditSwitch bool) HandoffDetail {
	out := HandoffDetail{
		HandoffID:            h.ID,
		PredecessorSessionID: h.SessionID,
		Trigger:              h.TriggerKind,
	}
	switch {
	case creditSwitch:
		out.AccountSwitch = true
	case h.TriggerKind == HandoffTriggerAuto, h.TriggerKind == HandoffTriggerHibernate:
		if h.TriggerContext != nil && h.TriggerThreshold != nil {
			ctx, threshold := *h.TriggerContext, *h.TriggerThreshold
			out.Context = &ctx
			out.Threshold = &threshold
		}
	default:
		if h.RequesterKind == RequesterKindAgent || h.RequesterKind == RequesterKindHuman {
			out.RequestedBy = string(h.RequesterKind)
			// The session that asked for its own handoff needs no name.
			if requester != "" && (h.RequesterSessionID == nil || *h.RequesterSessionID != h.SessionID) {
				out.Requester = requester
			}
		}
		if reason := strings.Join(strings.Fields(h.Reason), " "); reason != "" {
			out.Reason = truncateRunes(reason, HandoffReasonMax)
		}
	}
	changes := map[string][2]string{}
	if before.Tool != "" && after.Tool != "" && !strings.EqualFold(before.Tool, after.Tool) {
		changes["tool"] = [2]string{before.Tool, after.Tool}
	}
	if before.Model != "" && after.Model != "" && CanonicalModelID(before.Model) != CanonicalModelID(after.Model) {
		changes["model"] = [2]string{before.Model, after.Model}
	}
	if before.Effort != "" && after.Effort != "" && !strings.EqualFold(before.Effort, after.Effort) {
		changes["effort"] = [2]string{before.Effort, after.Effort}
	}
	if len(changes) > 0 {
		out.Changes = changes
	}
	return out
}

type handoffLine struct {
	Cause   InviteCause     `json:"cause"`
	Handoff json.RawMessage `json:"handoff"`
}

// readHandoffLine reads a line's data field by field: a field of another type
// is left empty.
func readHandoffLine(data []byte) handoffLine {
	var l handoffLine
	_ = json.Unmarshal(data, &l)
	return l
}

func IsHandoffLine(data []byte) bool {
	return readHandoffLine(data).Cause == InviteCauseHandoff
}

// HandoffLineID is the handoff a line is about, 0 when the line does not say.
func HandoffLineID(data []byte) int64 {
	var nested struct {
		HandoffID float64 `json:"handoff_id"`
	}
	_ = json.Unmarshal(readHandoffLine(data).Handoff, &nested)
	return int64(nested.HandoffID)
}

// SharedHandoffLine is the handoff line anyone in the thread reads: which session
// handed off, its lifecycle stage and which session took over. It is an invited
// event whose actor is Odea without a name, so nothing else of the line leaves.
func SharedHandoffLine(data []byte) (content string, shared InvitedEvent) {
	var detail HandoffDetail
	_ = json.Unmarshal(readHandoffLine(data).Handoff, &detail)
	kept := HandoffDetail{
		Hibernated:           detail.Hibernated,
		Predecessor:          detail.Predecessor,
		PredecessorSessionID: detail.PredecessorSessionID,
		Stage:                detail.Stage,
		Successor:            detail.Successor,
		SuccessorSessionID:   detail.SuccessorSessionID,
	}
	if detail.Relay > 0 {
		kept.Relay = detail.Relay
		if tool, ok := detail.Changes["tool"]; ok {
			kept.Changes = map[string][2]string{"tool": tool}
		}
	}
	shared = InvitedEvent{Actor: EventActor{Kind: EventActorSystem}, Cause: InviteCauseHandoff, Handoff: &kept}
	text := func(v string) string {
		if v != "" {
			return v
		}
		return "a session"
	}
	pred := text(kept.Predecessor)
	switch kept.Stage {
	case HandoffLineStageNoteDeposited:
		return HandoffNoteDepositedContent(pred, kept.Hibernated), shared
	case HandoffLineStageLaunchRequested:
		return HandoffLaunchRequestedContent(pred), shared
	default:
		named := kept
		named.Predecessor, named.Successor = pred, text(kept.Successor)
		return HandoffTakeoverContent(named), shared
	}
}

func HandoffTakeoverContent(line HandoffDetail) string {
	if line.Relay <= 0 {
		return HandoffLineContent(line.Predecessor, line.Successor)
	}
	content := fmt.Sprintf("handoff: %s, relay %d", line.Successor, line.Relay)
	if tool, ok := line.Changes["tool"]; ok {
		content += fmt.Sprintf(", %s → %s", WelcomeToolLabel(tool[0]), WelcomeToolLabel(tool[1]))
	}
	return content
}

func HandoffLineContent(predecessor, successor string) string {
	return fmt.Sprintf("handoff: %s handed over to %s", predecessor, successor)
}

func HandoffNoteDepositedContent(predecessor string, hibernated bool) string {
	if hibernated {
		return fmt.Sprintf("handoff: %s deposited its handoff note (automatic warm hibernation, woken automatically by the next message)", predecessor)
	}
	return fmt.Sprintf("handoff: %s deposited its handoff note", predecessor)
}

func HandoffLaunchRequestedContent(predecessor string) string {
	return fmt.Sprintf("handoff: successor launched for %s", predecessor)
}

func HandoffRequestLine(handoff Handoff) string {
	if handoff.State == HandoffStateLaunch {
		var params struct {
			FallbackCredit bool `json:"fallback_credit"`
		}
		if len(handoff.Parameters) > 0 {
			_ = json.Unmarshal(handoff.Parameters, &params)
		}
		if params.FallbackCredit {
			return "paused on credit — successor launch queued immediately without a handoff note"
		}
		return "successor launch queued"
	}
	if handoff.DueAt != nil {
		return "writing its handoff note (before " + handoff.DueAt.UTC().Format("15:04 UTC") + ")"
	}
	return "handoff requested"
}
