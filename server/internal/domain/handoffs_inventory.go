package domain

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"unicode/utf8"
)

// SortHandoffThreads returns a copy of threads sorted from most recently active
// to oldest (LastActivityAt descending, then ID descending). If no thread has
// LastActivityAt set, the received order is preserved.
func SortHandoffThreads(threads []HandoffThreadInventory) []HandoffThreadInventory {
	out := make([]HandoffThreadInventory, len(threads))
	copy(out, threads)
	hasActivity := false
	for _, t := range out {
		if t.LastActivityAt != nil && !t.LastActivityAt.IsZero() {
			hasActivity = true
			break
		}
	}
	if !hasActivity {
		return out
	}
	sort.SliceStable(out, func(i, j int) bool {
		ti, tj := out[i].LastActivityAt, out[j].LastActivityAt
		switch {
		case ti != nil && tj != nil && !ti.Equal(*tj):
			return ti.After(*tj)
		case ti != nil && tj == nil:
			return true
		case ti == nil && tj != nil:
			return false
		default:
			return out[i].ID > out[j].ID
		}
	})
	return out
}

func shortThreadSummary(t HandoffThreadInventory) string {
	var tags []string
	if t.Alone {
		tags = append(tags, "alone")
	}
	nReq := len(t.RequestsForMe) + len(t.RequestsFromMe)
	if nReq > 0 {
		tags = append(tags, fmt.Sprintf("%d req.", nReq))
	}
	if len(t.Wakeups) > 0 {
		tags = append(tags, fmt.Sprintf("%d wake.", len(t.Wakeups)))
	}
	info := ""
	if len(tags) > 0 {
		info = " (" + strings.Join(tags, ", ") + ")"
	}
	return fmt.Sprintf(`"%s" (thread #%d)%s`, handoffName(t.Subject, 28), t.ID, info)
}

func handoffStalePinnedLine(threads []HandoffThreadInventory) string {
	var parts []string
	for _, thread := range threads {
		if len(thread.StalePinnedDocIDs) == 0 {
			continue
		}
		ids := make([]string, 0, len(thread.StalePinnedDocIDs))
		for _, id := range thread.StalePinnedDocIDs {
			ids = append(ids, fmt.Sprintf("#%d", id))
		}
		parts = append(parts, fmt.Sprintf("thread %d %s", thread.ID, strings.Join(ids, " ")))
	}
	if len(parts) == 0 {
		return ""
	}
	gestures := ". `odea doc confirm <thread> <n>`, edit it, or `odea doc unpin`."
	head := "Stale pinned documents: " + strings.Join(parts, ", ")
	return truncateRunes(head, HandoffMemoryAidMax-utf8.RuneCountInString(gestures)) + gestures
}

// HandoffLineThreadsUnread stands for the memory aid when the outgoing
// session's threads could not be read.
const HandoffLineThreadsUnread = "Your threads could not be listed here: `odea threads` shows them, `odea requests` what awaits you."

// HandoffMemoryAidLines builds up to 3 breadcrumb lines (each <= HandoffMemoryAidMax characters)
// reminding the outgoing session of its open threads that Odea hands over
// automatically. Returns nil when there are no open threads.
func HandoffMemoryAidLines(threads []HandoffThreadInventory) []string {
	items := SortHandoffThreads(threads)
	if len(items) == 0 {
		return nil
	}
	header := fmt.Sprintf("Threads handed over automatically (%d, no need to list from memory): ", len(items))
	var lines []string
	maxLines := HandoffOutgoingReminderMax
	staleLine := handoffStalePinnedLine(items)
	if staleLine != "" {
		maxLines--
	}
	current := header
	remaining := 0
	for idx, f := range items {
		chunk := shortThreadSummary(f)
		sep := ""
		if current != header {
			sep = ", "
		}
		reserveEnd := 0
		if idx < len(items)-1 {
			reserveEnd = 18
		}
		if utf8.RuneCountInString(current)+utf8.RuneCountInString(sep)+utf8.RuneCountInString(chunk) <= HandoffMemoryAidMax-reserveEnd {
			current += sep + chunk
			continue
		}
		if len(lines)+1 >= maxLines {
			remaining = len(items) - idx
			break
		}
		lines = append(lines, truncateRunes(current, HandoffMemoryAidMax))
		current = "Threads (cont.): " + chunk
	}
	if remaining > 0 {
		addition := fmt.Sprintf(" (+%d more)", remaining)
		if utf8.RuneCountInString(current)+utf8.RuneCountInString(addition) <= HandoffMemoryAidMax {
			current += addition
		} else {
			current = truncateRunes(current, HandoffMemoryAidMax-utf8.RuneCountInString(addition)) + addition
		}
	}
	if current != "" && current != header {
		lines = append(lines, truncateRunes(current, HandoffMemoryAidMax))
	}
	if staleLine != "" {
		lines = append(lines, staleLine)
	}
	return lines
}

// LaunchedToolChange returns the tool a successor was really launched with when
// it differs from the predecessor's tool, "" otherwise. The launch action is the
// single source of truth: the wake-up, the note timeout rescue and the retry on
// another subscription all write the tool they launch with there.
func LaunchedToolChange(launchParams []byte, predecessorTool string) string {
	var p struct {
		Tool string `json:"tool"`
	}
	if len(launchParams) == 0 || json.Unmarshal(launchParams, &p) != nil {
		return ""
	}
	launched := strings.TrimSpace(p.Tool)
	if launched == "" || launched == strings.TrimSpace(predecessorTool) {
		return ""
	}
	return launched
}

// CheckHandoffAttachment validates whether a declaring successor may take over
// the predecessor's threads and state. Returns "" if valid, or the abandonment
// reason if the successor declared under a mismatched agent/machine/project.
func CheckHandoffAttachment(
	oldAgentID, newAgentID int64,
	oldMachineID, newMachineID int64,
	oldRepo, newRepo string,
	expectedTool string,
) string {
	if oldAgentID == newAgentID {
		return ""
	}
	if strings.TrimSpace(expectedTool) != "" {
		if oldMachineID > 0 && oldMachineID == newMachineID &&
			strings.TrimSpace(oldRepo) == strings.TrimSpace(newRepo) {
			return ""
		}
		return "cross-tool successor declared on another machine or another project: threads are not transferred to it"
	}
	return "successor declared under another agent (different project): threads are not transferred to it"
}
