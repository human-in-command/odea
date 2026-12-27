package domain

import (
	"fmt"
	"unicode/utf8"
)

func HandoffLineRequest(requester string, delayMin float64) string {
	fixed := fmt.Sprintf(
		": write for yourself after a memory wipe, re-read your latest messages first; "+
			"session sub-agents are lost, wait for them. Include your role and mandate, posture, durable human instructions, active workstreams with exact references (thread, document, deliverable, PR or branch), running watchers and tasks to re-attach, delegated sessions and workspaces, open discussions with established facts and pending approvals, current state (done vs remaining), and the exact next action. Odea serves decisions and pinned documents: cite their numbers, never copy them; write what only you know. Do not abbreviate or skimp on details. Within %s: odea help handoff-note.",
		formatHandoffMinutes(delayMin),
	)
	start := "Handoff requested by "
	budget := HandoffBreadcrumbMax - utf8.RuneCountInString(start) - utf8.RuneCountInString(fixed)
	if budget < 1 {
		budget = 1
	}
	return start + handoffName(requester, budget) + fixed
}

func HandoffAutoLineRequest(contextUsed, threshold int, delayMin float64) string {
	return fmt.Sprintf(
		"Auto handoff: your context %s exceeds the %s threshold. "+
			"Write for yourself after a memory wipe, re-read your latest messages, wait for "+
			"sub-agents. Include your role and mandate, posture, durable human instructions, active workstreams with exact references (thread, document, deliverable, PR or branch), running watchers and tasks to re-attach, delegated sessions and workspaces, open discussions with established facts and pending approvals, current state (done vs remaining), and the exact next action. Odea serves decisions and pinned documents: cite their numbers, never copy them; write what only you know. Do not abbreviate or skimp on details. Within %s: odea help handoff-note.",
		formatTokensK(contextUsed),
		formatTokensK(threshold),
		formatHandoffMinutes(delayMin),
	)
}

func HandoffAutoInTurnNotice(contextUsed, threshold int) string {
	return fmt.Sprintf(
		"Pre-compaction notice: your context %s reached the %s auto-handoff threshold while you are working. "+
			"No deadline yet; finish your current step if quick, or hand over before compaction "+
			"(odea help handoff-note, then odea handoff-note).",
		formatTokensK(contextUsed),
		formatTokensK(threshold),
	)
}

func HandoffHibernateLineRequest(delayMin float64) string {
	return fmt.Sprintf(
		"Automatic warm hibernation: idle session above context floor, put to sleep by Odea, not by a request from anyone. "+
			"Deposit your handoff note; a fresh session wakes automatically on the next message. Include your role and mandate, posture, durable human instructions, active workstreams with exact references (thread, document, deliverable, PR or branch), running watchers and tasks to re-attach, delegated sessions and workspaces, open discussions with established facts and pending approvals, current state (done vs remaining), and the exact next action. Odea serves decisions and pinned documents: cite their numbers, never copy them; write what only you know. Do not abbreviate or skimp on details. Within %s: odea help handoff-note.",
		formatHandoffMinutes(delayMin),
	)
}
