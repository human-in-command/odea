package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"odea/shared/apiv3"
)

const ThreadStepsStaleAfter = 24 * time.Hour

func ValidateThreadStepsWritable(state string) *Refusal {
	switch state {
	case ThreadStateOpen:
		return nil
	case ThreadStateClosed:
		return Conflict(
			apiv3.CodeThreadClosed,
			"Steps cannot be changed on a closed thread.",
			"Reopen the thread before updating its steps.",
		)
	case ThreadStateArchived:
		return Conflict(
			apiv3.CodeThreadArchived,
			"Steps cannot be changed on an archived thread.",
			"Choose an active thread.",
		)
	default:
		return Conflict(
			apiv3.CodeThreadClosed,
			"Steps cannot be changed while this thread is not open.",
			"Reopen the thread before updating its steps.",
		)
	}
}

func ValidateThreadStepsInput(version string, inputs []ThreadStepInput) (string, []ThreadStepInput, *Refusal) {
	cleanVersion := strings.TrimSpace(version)
	if cleanVersion == "" {
		return "", nil, InvalidInput(
			apiv3.CodeInvalidField,
			"The current steps version is required to replace the step list.",
			"Read the thread's steps.version and pass it in the version field.",
			apiv3.FieldProblem{Name: "version", Problem: "is required"},
		)
	}
	if len(inputs) > apiv3.ThreadStepsMax {
		return "", nil, InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("A thread can have at most %d steps.", apiv3.ThreadStepsMax),
			fmt.Sprintf("Keep at most %d steps in the list.", apiv3.ThreadStepsMax),
			apiv3.FieldProblem{Name: "steps", Problem: fmt.Sprintf("must contain at most %d items", apiv3.ThreadStepsMax)},
		)
	}

	cleaned := make([]ThreadStepInput, len(inputs))
	seenIDs := make(map[int64]bool, len(inputs))
	inProgressCount := 0
	for i, raw := range inputs {
		item, ref := validateSingleStepInput(i, raw, seenIDs)
		if ref != nil {
			return "", nil, ref
		}
		if item.Status == ThreadStepStatusInProgress {
			inProgressCount++
			if inProgressCount > 1 {
				return "", nil, InvalidInput(
					apiv3.CodeInvalidField,
					"At most one step can be in progress at a time.",
					"Keep only one step with status 'in_progress'.",
					apiv3.FieldProblem{Name: fmt.Sprintf("steps[%d].status", i), Problem: "only one step may be 'in_progress'"},
				)
			}
		}
		cleaned[i] = item
	}
	return cleanVersion, cleaned, nil
}

func validateSingleStepInput(index int, raw ThreadStepInput, seenIDs map[int64]bool) (ThreadStepInput, *Refusal) {
	body := strings.TrimSpace(raw.Body)
	length := utf8.RuneCountInString(body)
	if length < apiv3.ThreadStepBodyMinLen || length > apiv3.ThreadStepBodyMaxLen {
		return ThreadStepInput{}, InvalidInput(
			apiv3.CodeInvalidField,
			fmt.Sprintf("Step text must be between %d and %d characters.", apiv3.ThreadStepBodyMinLen, apiv3.ThreadStepBodyMaxLen),
			fmt.Sprintf("Provide step text between %d and %d characters.", apiv3.ThreadStepBodyMinLen, apiv3.ThreadStepBodyMaxLen),
			apiv3.FieldProblem{Name: fmt.Sprintf("steps[%d].body", index), Problem: fmt.Sprintf("must be between %d and %d characters", apiv3.ThreadStepBodyMinLen, apiv3.ThreadStepBodyMaxLen)},
		)
	}
	status := ThreadStepStatus(strings.TrimSpace(string(raw.Status)))
	if status == "" {
		status = ThreadStepStatusToDiscuss
	}
	if !status.Valid() {
		return ThreadStepInput{}, InvalidInput(
			apiv3.CodeInvalidField,
			"Step status must be 'to_discuss', 'in_progress', or 'done'.",
			"Set status to 'to_discuss', 'in_progress', or 'done'.",
			apiv3.FieldProblem{Name: fmt.Sprintf("steps[%d].status", index), Problem: "must be 'to_discuss', 'in_progress', or 'done'"},
		)
	}
	var idCopy *int64
	if raw.ID != nil {
		if *raw.ID <= 0 {
			return ThreadStepInput{}, InvalidInput(
				apiv3.CodeInvalidField,
				"Step IDs must be positive integers.",
				"Omit id for new steps or pass an existing positive step id.",
				apiv3.FieldProblem{Name: fmt.Sprintf("steps[%d].id", index), Problem: "must be a positive integer"},
			)
		}
		if seenIDs[*raw.ID] {
			return ThreadStepInput{}, InvalidInput(
				apiv3.CodeInvalidField,
				fmt.Sprintf("Duplicate step ID %d in steps list.", *raw.ID),
				"List each existing step ID at most once.",
				apiv3.FieldProblem{Name: fmt.Sprintf("steps[%d].id", index), Problem: "duplicate step id"},
			)
		}
		seenIDs[*raw.ID] = true
		v := *raw.ID
		idCopy = &v
	}
	return ThreadStepInput{ID: idCopy, Body: body, Status: status}, nil
}

func ThreadStepsVersion(steps []ThreadStep) string {
	if len(steps) == 0 {
		return "0"
	}
	digest := sha256.New()
	for _, step := range steps {
		var statusAt int64
		if step.StatusAt != nil {
			statusAt = step.StatusAt.UTC().UnixNano()
		}
		_, _ = fmt.Fprintf(digest, "%d|%s|%d:%s|%d|%d|%d\n",
			step.ID,
			step.Status,
			len(step.Body),
			step.Body,
			step.AddedAt.UTC().UnixNano(),
			statusAt,
			step.UpdatedAt.UTC().UnixNano(),
		)
	}
	sum := digest.Sum(nil)
	return hex.EncodeToString(sum[:8])
}

func ThreadStepsLastUpdatedAt(steps []ThreadStep) *time.Time {
	if len(steps) == 0 {
		return nil
	}
	latest := steps[0].UpdatedAt.UTC()
	for _, s := range steps[1:] {
		if u := s.UpdatedAt.UTC(); u.After(latest) {
			latest = u
		}
	}
	return &latest
}

func SessionWorkingForSteps(state SessionState, inTurn bool) bool {
	if inTurn {
		return true
	}
	return state == SessionStateBusy
}

func ThreadStepsStale(steps []ThreadStep, hasWorkingSession bool, now time.Time) bool {
	if !hasWorkingSession || len(steps) == 0 {
		return false
	}
	last := ThreadStepsLastUpdatedAt(steps)
	if last == nil {
		return false
	}
	return !now.UTC().Before(last.Add(ThreadStepsStaleAfter))
}

func BuildThreadStepsView(steps []ThreadStep, hasWorkingSession bool, now time.Time) ThreadStepsView {
	items := make([]ThreadStep, len(steps))
	copy(items, steps)
	visible, hiddenDone := selectVisibleThreadSteps(items)
	return ThreadStepsView{
		Version:    ThreadStepsVersion(items),
		Items:      items,
		Visible:    visible,
		HiddenDone: hiddenDone,
		Stale:      ThreadStepsStale(items, hasWorkingSession, now),
		UpdatedAt:  ThreadStepsLastUpdatedAt(items),
	}
}

func selectVisibleThreadSteps(steps []ThreadStep) ([]ThreadStep, int) {
	if len(steps) <= apiv3.ThreadStepsShownMax {
		out := make([]ThreadStep, len(steps))
		copy(out, steps)
		return out, 0
	}
	var doneIndices []int
	for i, step := range steps {
		if step.Status == ThreadStepStatusDone {
			doneIndices = append(doneIndices, i)
		}
	}
	sort.Slice(doneIndices, func(a, b int) bool {
		left, right := doneIndices[a], doneIndices[b]
		leftAt := stepDoneTimestamp(steps[left])
		rightAt := stepDoneTimestamp(steps[right])
		if !leftAt.Equal(rightAt) {
			return leftAt.Before(rightAt)
		}
		if steps[left].ID != steps[right].ID {
			return steps[left].ID < steps[right].ID
		}
		return left < right
	})

	excess := len(steps) - apiv3.ThreadStepsShownMax
	hideCount := excess
	if hideCount > len(doneIndices) {
		hideCount = len(doneIndices)
	}
	hidden := make(map[int]bool, hideCount)
	for _, idx := range doneIndices[:hideCount] {
		hidden[idx] = true
	}

	remaining := make([]ThreadStep, 0, len(steps)-hideCount)
	for i, step := range steps {
		if !hidden[i] {
			remaining = append(remaining, step)
		}
	}
	if len(remaining) <= apiv3.ThreadStepsShownMax {
		return remaining, hideCount
	}
	return capVisibleNonDoneSteps(remaining), hideCount
}

func stepDoneTimestamp(step ThreadStep) time.Time {
	if step.StatusAt != nil && !step.StatusAt.IsZero() {
		return step.StatusAt.UTC()
	}
	return step.UpdatedAt.UTC()
}

func capVisibleNonDoneSteps(remaining []ThreadStep) []ThreadStep {
	inProgressIdx := -1
	for i, step := range remaining {
		if step.Status == ThreadStepStatusInProgress {
			inProgressIdx = i
			break
		}
	}
	if inProgressIdx < apiv3.ThreadStepsShownMax {
		out := make([]ThreadStep, apiv3.ThreadStepsShownMax)
		copy(out, remaining[:apiv3.ThreadStepsShownMax])
		return out
	}
	out := make([]ThreadStep, 0, apiv3.ThreadStepsShownMax)
	out = append(out, remaining[:apiv3.ThreadStepsShownMax-1]...)
	out = append(out, remaining[inProgressIdx])
	return out
}

func PlanThreadStepsReplacement(
	threadID int64,
	current []ThreadStep,
	incoming []ThreadStepInput,
	expectedVersion string,
	actorAgentID int64,
	now time.Time,
) (ThreadStepsPlan, error) {
	now = now.UTC()
	currentVersion := ThreadStepsVersion(current)
	if expectedVersion != currentVersion {
		return ThreadStepsPlan{}, NewStaleThreadStepsError(currentVersion, current)
	}

	matchIdx, matched, ref := matchIncomingSteps(current, incoming)
	if ref != nil {
		return ThreadStepsPlan{}, ref
	}

	plan := ThreadStepsPlan{
		Final:           make([]ThreadStep, len(incoming)),
		ModifiedInPlace: make([]bool, len(incoming)),
	}
	for idx, cur := range current {
		if !matched[idx] {
			plan.DeleteIDs = append(plan.DeleteIDs, cur.ID)
			plan.Changes = append(plan.Changes, ThreadStepChange{
				Kind:   EventKindStepRemoved,
				StepID: cur.ID,
				Body:   cur.Body,
				From:   cur.Status,
			})
		}
	}
	for i, in := range incoming {
		if matchIdx[i] < 0 {
			var statusAt *time.Time
			if in.Status != ThreadStepStatusToDiscuss {
				t := now
				statusAt = &t
			}
			plan.Final[i] = ThreadStep{
				ThreadID:  threadID,
				Body:      in.Body,
				Status:    in.Status,
				AddedAt:   now,
				AddedBy:   actorAgentID,
				StatusAt:  statusAt,
				UpdatedAt: now,
			}
			plan.Changes = append(plan.Changes, ThreadStepChange{
				Kind:      EventKindStepAdded,
				StepIndex: i,
				Body:      in.Body,
				To:        in.Status,
			})
			continue
		}
		cur := current[matchIdx[i]]
		next := cur
		statusChanged := cur.Status != in.Status
		bodyChanged := cur.Body != in.Body
		if statusChanged || bodyChanged {
			next.Body = in.Body
			next.Status = in.Status
			next.UpdatedAt = now
			if statusChanged {
				t := now
				next.StatusAt = &t
			}
			prevBody := ""
			if bodyChanged {
				prevBody = cur.Body
			}
			plan.ModifiedInPlace[i] = true
			plan.Changes = append(plan.Changes, ThreadStepChange{
				Kind:         EventKindStepStatus,
				StepIndex:    i,
				StepID:       cur.ID,
				Body:         in.Body,
				PreviousBody: prevBody,
				From:         cur.Status,
				To:           in.Status,
			})
		}
		plan.Final[i] = next
	}

	reinsertFrom := computeStepReinsertFrom(plan.Final)
	plan.ReinsertFrom = reinsertFrom
	if len(plan.DeleteIDs) == 0 && len(plan.Changes) == 0 && reinsertFrom < len(plan.Final) {
		for i := reinsertFrom; i < len(plan.Final); i++ {
			plan.Final[i].UpdatedAt = now
		}
	}
	plan.Changed = len(plan.DeleteIDs) > 0 || len(plan.Changes) > 0 || reinsertFrom < len(plan.Final)
	return plan, nil
}

func matchIncomingSteps(current []ThreadStep, incoming []ThreadStepInput) ([]int, []bool, *Refusal) {
	byID := make(map[int64]int, len(current))
	for idx, cur := range current {
		byID[cur.ID] = idx
	}
	matched := make([]bool, len(current))
	matchIdx := make([]int, len(incoming))
	for i := range matchIdx {
		matchIdx[i] = -1
	}
	for i, in := range incoming {
		if in.ID == nil || *in.ID <= 0 {
			continue
		}
		idx, ok := byID[*in.ID]
		if !ok {
			return nil, nil, InvalidInput(
				apiv3.CodeInvalidField,
				fmt.Sprintf("Step ID %d does not exist in this thread.", *in.ID),
				"Reload the thread steps and use valid step IDs.",
				apiv3.FieldProblem{Name: fmt.Sprintf("steps[%d].id", i), Problem: "does not exist in this thread"},
			)
		}
		matchIdx[i] = idx
		matched[idx] = true
	}
	for i, in := range incoming {
		if matchIdx[i] >= 0 {
			continue
		}
		for idx, cur := range current {
			if !matched[idx] && cur.Body == in.Body {
				matchIdx[i] = idx
				matched[idx] = true
				break
			}
		}
	}
	return matchIdx, matched, nil
}

func computeStepReinsertFrom(final []ThreadStep) int {
	var lastID int64
	for i, step := range final {
		if step.ID <= 0 || step.ID <= lastID {
			return i
		}
		lastID = step.ID
	}
	return len(final)
}

func BuildThreadStepSystemLine(actor EventActor, change ThreadStepChange, persisted []ThreadStep) (string, ThreadEvent, error) {
	stepID := change.StepID
	if change.Kind != EventKindStepRemoved && change.StepIndex >= 0 && change.StepIndex < len(persisted) {
		stepID = persisted[change.StepIndex].ID
	}
	switch change.Kind {
	case EventKindStepAdded:
		event := StepAddedEvent{
			Actor:  actor,
			Body:   change.Body,
			Status: change.To,
			StepID: stepID,
		}
		return fmt.Sprintf("Step added (%s): %s", change.To, change.Body), event, nil
	case EventKindStepStatus:
		event := StepStatusEvent{
			Actor:        actor,
			Body:         change.Body,
			From:         change.From,
			PreviousBody: change.PreviousBody,
			StepID:       stepID,
			To:           change.To,
		}
		if change.From != change.To {
			return fmt.Sprintf("Step status %s -> %s: %s", change.From, change.To, change.Body), event, nil
		}
		return fmt.Sprintf("Step updated: %s", change.Body), event, nil
	case EventKindStepRemoved:
		event := StepRemovedEvent{
			Actor:  actor,
			Body:   change.Body,
			Status: change.From,
			StepID: stepID,
		}
		return fmt.Sprintf("Step removed: %s", change.Body), event, nil
	default:
		return "", nil, ErrUnknownEventKind
	}
}

func ThreadStepsToWire(steps []ThreadStep, addedBy func(int64) *string) []apiv3.ThreadStep {
	out := make([]apiv3.ThreadStep, len(steps))
	for i, step := range steps {
		var statusAt *string
		if step.StatusAt != nil && !step.StatusAt.IsZero() {
			s := step.StatusAt.UTC().Format(time.RFC3339Nano)
			statusAt = &s
		}
		var author *string
		if addedBy != nil {
			author = addedBy(step.AddedBy)
		}
		out[i] = apiv3.ThreadStep{
			AddedAt:   step.AddedAt.UTC().Format(time.RFC3339Nano),
			AddedBy:   author,
			Body:      step.Body,
			ID:        step.ID,
			Status:    step.Status,
			StatusAt:  statusAt,
			UpdatedAt: step.UpdatedAt.UTC().Format(time.RFC3339Nano),
		}
	}
	return out
}
