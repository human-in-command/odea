package domain

import (
	"encoding/json"
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

const HandoffReasonMax = 120

const ReplacedHandoffReason = "another session took over its work"

// A completed takeover omits the stage field, for backward compatibility with older rows.
const (
	HandoffLineStageNoteDeposited      = "note_deposited"
	HandoffLineStageWakeWaiting        = "wake_waiting"
	HandoffLineStageSuccessorWaiting   = "successor_waiting"
	HandoffLineStageSuccessorCancelled = "successor_cancelled"
	HandoffLineStageLaunchRequested    = "launch_requested"
	HandoffLineStageReplaced           = "replaced"
)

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

func readHandoffLine(data []byte) handoffLine {
	var l handoffLine
	_ = json.Unmarshal(data, &l)
	return l
}

func (l handoffLine) stage() string {
	var detail HandoffDetail
	_ = json.Unmarshal(l.Handoff, &detail)
	return detail.Stage
}

func HandoffLineStage(data []byte) string {
	return readHandoffLine(data).stage()
}

func IsSameHandoffLine(posted, stored string) bool {
	if IsAddedHandoffLine(posted) || IsAddedHandoffLine(stored) {
		return posted == stored
	}
	return true
}

func IsReplacedLine(data []byte) bool {
	return readHandoffLine(data).stage() == HandoffLineStageReplaced
}

func IsHandoffLine(data []byte) bool {
	return readHandoffLine(data).Cause == InviteCauseHandoff
}

func HandoffLineID(data []byte) int64 {
	var nested struct {
		HandoffID float64 `json:"handoff_id"`
	}
	_ = json.Unmarshal(readHandoffLine(data).Handoff, &nested)
	return int64(nested.HandoffID)
}

// It is an invited event whose actor is Odea without a name, so nothing else of the line leaves.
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
	case HandoffLineStageWakeWaiting:
		return HandoffWakeWaitingContent(pred, kept.WaitCause), shared
	case HandoffLineStageLaunchRequested:
		return HandoffLaunchRequestedContent(pred), shared
	case HandoffLineStageSuccessorWaiting:
		return HandoffSuccessorWaitingContent(pred), shared
	case HandoffLineStageSuccessorCancelled:
		return HandoffSuccessorCancelledContent(pred), shared
	case HandoffLineStageReplaced:
		return HandoffReplacedContent(text(kept.Successor), pred), shared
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

func IsAddedHandoffLine(stage string) bool {
	return stage == HandoffLineStageSuccessorWaiting ||
		stage == HandoffLineStageSuccessorCancelled ||
		stage == HandoffLineStageWakeWaiting
}

func HandoffWakeWaitingContent(predecessor string, cause WakeWaitCause) string {
	switch cause {
	case WakeWaitNoCredit:
		return fmt.Sprintf("handoff: wake-up of %s waits for credit: no usable subscription is free; it will wake automatically when credit returns", predecessor)
	case WakeWaitSeatLevels:
		return fmt.Sprintf("handoff: wake-up of %s is waiting: no model allowed by the seat is free; it will wake automatically when one is", predecessor)
	default:
		return fmt.Sprintf("handoff: wake-up of %s is waiting", predecessor)
	}
}

func HandoffSuccessorWaitingContent(predecessor string) string {
	return fmt.Sprintf("handoff: the successor of %s waits: no model allowed by the seat is free", predecessor)
}

func HandoffSuccessorWaitingWithCauseContent(predecessor string, cause HandoffWaitCause) string {
	if cause == HandoffWaitLevelsUnread {
		return fmt.Sprintf("handoff: the successor of %s waits: its seat levels could not be read", predecessor)
	}
	return HandoffSuccessorWaitingContent(predecessor)
}

func HandoffSuccessorCancelledContent(predecessor string) string {
	return fmt.Sprintf("handoff: %s closed before its successor launched; its handoff note is kept", predecessor)
}

func HandoffLaunchRequestedContent(predecessor string) string {
	return fmt.Sprintf("handoff: successor launched for %s", predecessor)
}

func HandoffReplacedContent(successor, predecessor string) string {
	return fmt.Sprintf("handoff: %s took over from %s, which was paused", successor, predecessor)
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
	if handoff.WaitsForLevels && handoff.DepositedAt != nil {
		return "handoff note kept — waiting for a model within the levels of the seat"
	}
	if handoff.DepositedAt != nil {
		return "handoff note deposited — successor launch waiting"
	}
	if handoff.DueAt != nil {
		return "writing its handoff note (before " + handoff.DueAt.UTC().Format("15:04 UTC") + ")"
	}
	return "handoff requested"
}
