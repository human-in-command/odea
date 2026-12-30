package domain

import (
	"fmt"
	"strings"
	"time"
)

const handoffStepBodyMax = 60

func ThreadStepsStaleAt(lastUpdatedAt, now time.Time) bool {
	return !now.UTC().Before(lastUpdatedAt.Add(ThreadStepsStaleAfter))
}

func StepsReminder(threadID int64, stale, delegatedEnded bool) *ConductReminder {
	var cause string
	switch {
	case delegatedEnded:
		cause = "a session delegated from it has ended since"
	case stale:
		cause = fmt.Sprintf("not updated for %d h", int(ThreadStepsStaleAfter.Hours()))
	default:
		return nil
	}
	return &ConductReminder{
		Rule: ConductRuleStepsStale,
		Line: fmt.Sprintf(
			"the steps of thread %d may be out of date (%s): read them with `odea steps %d` (newer connector) "+
				"and update what has moved.",
			threadID, cause, threadID,
		),
	}
}

func handoffStepsLine(threadID int64, steps []ThreadStep) string {
	visible, _ := selectVisibleThreadSteps(steps)
	parts := make([]string, 0, len(visible)+1)
	for _, step := range visible {
		body := handoffName(strings.Join(strings.Fields(step.Body), " "), handoffStepBodyMax)
		parts = append(parts, fmt.Sprintf("[%s] %s", strings.ReplaceAll(string(step.Status), "_", " "), body))
	}
	if omitted := len(steps) - len(visible); omitted > 0 {
		parts = append(parts, fmt.Sprintf("+%d not shown", omitted))
	}
	return fmt.Sprintf("Steps of #%d: %s.", threadID, strings.Join(parts, "; "))
}

func successorStepsLines(threads []HandoffThreadInventory) []string {
	var lines []string
	for _, thread := range threads {
		switch {
		case len(lines) >= HandoffThreadsMax:
			return append([]string{""}, lines...)
		case thread.StepsUnread:
			lines = append(lines, fmt.Sprintf("Steps of #%d could not be read.", thread.ID))
		case len(thread.Steps) > 0:
			lines = append(lines, handoffStepsLine(thread.ID, thread.Steps))
		}
	}
	if len(lines) == 0 {
		return nil
	}
	return append([]string{""}, lines...)
}
