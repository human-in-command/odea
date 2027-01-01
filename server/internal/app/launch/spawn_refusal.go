package launch

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"

	"odea/server/internal/app/toolaccounts"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	"odea/shared/apiv3"
)

// ownerKeptOutRefusal: the launch names a tool installed on the machine that
// the owner's decision keeps out (#971). The refusal says which tool, on which
// machine, why, the gesture that unblocks it and who can do it: only the human
// owner. Details carry the decision code; the interface writes its sentence.
func ownerKeptOutRefusal(actor domain.Actor, machineName string, inst domain.Installation, state string) *domain.Refusal {
	code := apiv3.CodeToolToConfirm
	why := fmt.Sprintf("Tool %q on machine %q is installed and detected, but its owner has not accepted it yet.", inst.Tool, machineName)
	whatToDo := "Only the human owner can accept it on the Machines page (Use), then launch again."
	if actor.Kind != domain.ActorSession {
		whatToDo = "Accept it on the Machines page (Use), then launch again."
	}
	switch state {
	case "excluded":
		code = apiv3.CodeToolExcluded
		why = fmt.Sprintf("Tool %q on machine %q is excluded by its owner.", inst.Tool, machineName)
		whatToDo = "Only the human owner can include it again on the Machines page (Use), then launch again."
		if actor.Kind != domain.ActorSession {
			whatToDo = "Include it again on the Machines page (Use), then launch again."
		}
	case "removed":
		code = apiv3.CodeToolRemoved
		why = fmt.Sprintf("Tool %q on machine %q has been marked removed by its owner.", inst.Tool, machineName)
		whatToDo = "Only the human owner can reinstall it and accept it on the Machines page (Use), then launch again."
		if actor.Kind != domain.ActorSession {
			whatToDo = "Reinstall it and accept it on the Machines page (Use), then launch again."
		}
	}
	var ref *domain.Refusal
	if actor.Kind == domain.ActorSession {
		ref = domain.Forbidden(code, why, whatToDo)
	} else {
		ref = domain.Conflict(code, why, whatToDo)
	}
	return ref.WithLaunchDetails(apiv3.LaunchRefusalDetails{
		ReasonCode: new(string(code)),
		Tool:       new(inst.Tool),
		Machine:    new(machineName),
	})
}

// refusalReasonCode: the machine-readable launch reason code of a refusal, if
// it carries one: its own code, else the reason_code of its details.
func refusalReasonCode(ref *domain.Refusal) string {
	if ref == nil {
		return ""
	}
	if code := apiv3.NormalizeLaunchReasonCode(string(ref.Code)); code != "" {
		return string(code)
	}
	if v := ref.LaunchDetails().ReasonCode; v != nil {
		if code := apiv3.NormalizeLaunchReasonCode(*v); code != "" {
			return string(code)
		}
	}
	return ""
}

// connectorFailure is what the server reads of a failed action's result. The
// result itself is stored as received, unknown keys included.
type connectorFailure struct {
	Detail     string
	Error      string
	Message    string
	Reason     string
	ReasonCode string
}

func readConnectorFailure(payload toolaccounts.ActionResultPayload) connectorFailure {
	text := func(key string) string {
		raw, ok := payload[key]
		if !ok {
			return ""
		}
		var s string
		if err := json.Unmarshal(raw, &s); err != nil {
			return ""
		}
		return s
	}
	return connectorFailure{
		Detail: text("detail"), Error: text("error"), Message: text("message"),
		Reason: text("reason"), ReasonCode: text("reason_code"),
	}
}

// extractActionReasonCode: the launch reason code a connector's action result
// carries next to its human-readable reason; "" when it carries none.
func extractActionReasonCode(payload toolaccounts.ActionResultPayload) string {
	return string(apiv3.NormalizeLaunchReasonCode(readConnectorFailure(payload).ReasonCode))
}

// CheckRepositoryApproval refuses a launch or a handoff in a project the owner
// has not approved on the machine: one rule for every tool.
func CheckRepositoryApproval(
	actor domain.Actor,
	machineID int64,
	machineName, tool, repo, folder string,
	installations []domain.Installation,
	choices []domain.InventoryChoice,
) *domain.Refusal {
	aimed := domain.RepositoryToApprove(tool, installations, repo, folder, choices)
	if aimed == nil {
		return nil
	}
	details := apiv3.LaunchRefusalDetails{
		MachineID:  new(machineID),
		Machine:    new(machineName),
		Tool:       new(tool),
		Repository: new(aimed.Repo),
		Key:        new(aimed.Key),
		Path:       new(aimed.Path),
	}
	if actor.Kind == domain.ActorSession {
		return domain.Forbidden(
			apiv3.CodeRepositoryNotApproved,
			fmt.Sprintf("Spawn refused: project %s is not approved on %s for %s.", aimed.Path, machineName, tool),
			"Only the human owner can approve this repository in the Machines view.",
		).WithLaunchDetails(details)
	}
	return domain.Conflict(
		apiv3.CodeRepositoryNeedsApproval,
		fmt.Sprintf("Project %s is not yet approved on %s: %s requires approval before spawning.", aimed.Path, machineName, tool),
		"Approve this repository in the Machines view (POST /api/v3/ui/machines/choices), then spawn again.",
	).WithLaunchDetails(details)
}

func extractActionFailureReason(in ActionResultInput, payload toolaccounts.ActionResultPayload) string {
	failure := readConnectorFailure(payload)
	detail := strings.TrimSpace(in.Detail)
	if detail == "" {
		detail = strings.TrimSpace(failure.Detail)
	}
	errText := strings.TrimSpace(failure.Error)
	if errText == "" {
		errText = strings.TrimSpace(failure.Reason)
	}
	if errText == "" {
		errText = strings.TrimSpace(failure.Message)
	}
	switch {
	case detail != "" && errText != "" && !strings.EqualFold(detail, errText):
		return detail + " (" + errText + ")"
	case detail != "":
		return detail
	case errText != "":
		return errText
	default:
		return "no reason provided"
	}
}

func extractSpawnActionThreads(act domain.Action) (targetThreadID, originThreadID int64) {
	var params struct {
		ThreadID       int64 `json:"thread_id"`
		OriginThreadID int64 `json:"origin_thread_id"`
	}
	if len(act.Parameters) > 0 {
		_ = json.Unmarshal(act.Parameters, &params)
	}
	targetThreadID = params.ThreadID
	if targetThreadID <= 0 && act.OriginThreadID != nil && *act.OriginThreadID > 0 {
		targetThreadID = *act.OriginThreadID
	}
	originThreadID = params.OriginThreadID
	if originThreadID <= 0 && targetThreadID <= 0 && act.OriginThreadID != nil && *act.OriginThreadID > 0 {
		originThreadID = *act.OriginThreadID
	}
	return targetThreadID, originThreadID
}

func uniquePositiveThreadIDs(ids ...int64) []int64 {
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 {
			continue
		}
		dup := false
		for _, prev := range out {
			if prev == id {
				dup = true
				break
			}
		}
		if !dup {
			out = append(out, id)
		}
	}
	return out
}

func formatSpawnRefusalMessage(role, machine, tool, model, reason, reasonCode string, details apiv3.LaunchRefusalDetails, targetThreadID, originThreadID int64) (string, domain.LaunchFailedEvent) {
	role = strings.TrimSpace(role)
	machine = strings.TrimSpace(machine)
	tool = strings.TrimSpace(tool)
	model = strings.TrimSpace(model)
	reason = strings.TrimSpace(reason)
	if reason == "" {
		reason = "spawn refused"
	}

	meta := make([]string, 0, 3)
	toolSpec := tool
	if model != "" {
		if toolSpec != "" && !strings.HasPrefix(model, tool+"/") {
			toolSpec += "/" + model
		} else {
			toolSpec = model
		}
	}
	switch {
	case toolSpec != "" && machine != "":
		meta = append(meta, fmt.Sprintf("%s on %s", toolSpec, machine))
	case toolSpec != "":
		meta = append(meta, toolSpec)
	case machine != "":
		meta = append(meta, "on "+machine)
	}
	if role != "" {
		meta = append(meta, "role: "+role)
	}

	var content string
	if len(meta) > 0 {
		content = fmt.Sprintf("Session launch refused (%s): %s", strings.Join(meta, ", "), reason)
	} else {
		content = fmt.Sprintf("Session launch refused: %s", reason)
	}

	ev := domain.LaunchFailedEvent{
		Machine:        machine,
		Model:          model,
		OriginThreadID: originThreadID,
		Reason:         reason,
		ReasonCode:     reasonCode,
		RefusalKind:    "spawn_refused",
		Role:           role,
		TargetThreadID: targetThreadID,
		Tool:           tool,
	}
	// Structured refusal details the interface writes its sentence from
	// (#1039): only the display facts, never identifiers.
	text := func(v *string) string {
		if v == nil {
			return ""
		}
		return strings.TrimSpace(*v)
	}
	ev.Label, ev.Path, ev.Provider = text(details.Label), text(details.Path), text(details.Provider)
	ev.Repository, ev.ResetsAt = text(details.Repository), text(details.ResetsAt)
	ev.TestedMin, ev.TestedMax, ev.ToolVersion = text(details.TestedMin), text(details.TestedMax), text(details.ToolVersion)
	return content, ev
}

func (s *Service) notifySpawnRefusal(
	ctx context.Context,
	targetThreadID, originThreadID int64,
	role, machine, tool, model, reason, reasonCode string,
	details apiv3.LaunchRefusalDetails,
) {
	if s.stores.Actions == nil {
		return
	}
	notifyThreads := uniquePositiveThreadIDs(targetThreadID, originThreadID)
	if len(notifyThreads) == 0 {
		return
	}
	now := s.clock.Now().UTC()
	content, refusal := formatSpawnRefusalMessage(role, machine, tool, model, reason, reasonCode, details, targetThreadID, originThreadID)
	_, evData, evErr := domain.EncodeEventFields(refusal)
	if evErr != nil {
		s.warnSpawnRefusal("spawn refusal line not written", targetThreadID, evErr)
		return
	}

	type posted struct {
		threadID int64
		msgID    int64
	}
	postedList := make([]posted, 0, len(notifyThreads))
	postAll := func(postCtx context.Context) error {
		for _, tid := range notifyThreads {
			mid, err := s.stores.Actions.PostThreadSystemMessage(postCtx, tid, content, "launch_failed", evData, now)
			if err != nil {
				s.warnSpawnRefusal("spawn refusal line not written", tid, err)
				continue
			}
			if mid > 0 {
				postedList = append(postedList, posted{threadID: tid, msgID: mid})
			}
		}
		return nil
	}
	if s.tx != nil {
		_ = s.tx.WithinTx(ctx, postAll)
	} else {
		_ = postAll(ctx)
	}

	for _, p := range postedList {
		refused := domain.LiveMessageCreated{
			ThreadID:  p.threadID,
			MessageID: p.msgID,
			Event:     "launch_failed",
			Kind:      "spawn_refused",
		}
		if s.messaging != nil {
			s.messaging.PublishThreadWakeup(ctx, p.threadID, refused, now)
		} else if s.bus != nil {
			ch := fmt.Sprintf("thread_%d", p.threadID)
			if ev, mErr := ports.NewEvent(refused, ch, now); mErr == nil {
				_ = s.bus.Publish(ctx, ch, ev)
			}
		}
	}
}

func formatSpawnFailureMessage(act domain.Action, reason, reasonCode string) (string, domain.LaunchFailedEvent) {
	var params struct {
		Tool           string `json:"tool"`
		Model          string `json:"model"`
		Machine        string `json:"machine"`
		Role           string `json:"role"`
		ThreadID       int64  `json:"thread_id"`
		OriginThreadID int64  `json:"origin_thread_id"`
	}
	if len(act.Parameters) > 0 {
		_ = json.Unmarshal(act.Parameters, &params)
	}
	tool := strings.TrimSpace(params.Tool)
	model := strings.TrimSpace(params.Model)
	machine := strings.TrimSpace(params.Machine)
	role := strings.TrimSpace(params.Role)
	targetThreadID, originThreadID := extractSpawnActionThreads(act)

	if strings.TrimSpace(reason) == "" {
		reason = "spawn failed"
	}
	verb := "failed"
	if act.State == domain.ActionStateRejected {
		verb = "rejected"
	}

	meta := make([]string, 0, 3)
	meta = append(meta, fmt.Sprintf("action #%d", act.ID))
	switch {
	case tool != "" && machine != "":
		meta = append(meta, fmt.Sprintf("%s on %s", tool, machine))
	case tool != "":
		meta = append(meta, tool)
	case machine != "":
		meta = append(meta, "on "+machine)
	}
	if role != "" {
		meta = append(meta, "role: "+role)
	}

	content := fmt.Sprintf("Session launch %s (%s): %s", verb, strings.Join(meta, ", "), reason)
	state := domain.LaunchFailureStateFailed
	if act.State == domain.ActionStateRejected {
		state = domain.LaunchFailureStateRejected
	}
	return content, domain.LaunchFailedEvent{
		Action:         act.ID,
		Machine:        machine,
		Model:          model,
		OriginThreadID: originThreadID,
		Reason:         reason,
		ReasonCode:     reasonCode,
		RefusalKind:    "spawn_refused",
		Role:           role,
		State:          state,
		TargetThreadID: targetThreadID,
		Tool:           tool,
	}
}

// warnSpawnRefusal logs a refusal line that could not be written: the refusal
// itself is already answered, so the failure is only reported.
func (s *Service) warnSpawnRefusal(msg string, threadID int64, err error) {
	if s.logger == nil {
		return
	}
	s.logger.Warn(msg, slog.Int64("thread_id", threadID), slog.String("error", err.Error()))
}
