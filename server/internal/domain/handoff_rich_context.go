package domain

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

func handoffNoteAddresseePrefix(sessionCode, sessionRole string, maxRunes int) string {
	code := strings.TrimSpace(sessionCode)
	role := strings.TrimSpace(sessionRole)
	if code == "" && role == "" {
		return ""
	}
	const suffix = ": handoff note requested, you write it. "
	budget := maxRunes - utf8.RuneCountInString(suffix)
	if budget < 1 {
		return ""
	}
	var target string
	switch {
	case code != "" && role != "":
		const sep = " ("
		const closeParen = ")"
		codeBudget := budget - utf8.RuneCountInString(sep) - utf8.RuneCountInString(closeParen)
		if codeBudget <= 0 {
			target = truncateRunes(code, budget)
			break
		}
		codeRunes := utf8.RuneCountInString(code)
		if codeRunes >= codeBudget {
			target = truncateRunes(code, budget)
			break
		}
		roleBudget := codeBudget - codeRunes
		target = code + sep + truncateRunes(role, roleBudget) + closeParen
	case code != "":
		target = truncateRunes(code, budget)
	default:
		target = truncateRunes(role, budget)
	}
	return target + suffix
}

func HandoffLineRequest(sessionCode, sessionRole, requester string, delayMin float64) string {
	fixed := fmt.Sprintf(
		": write for yourself after a memory wipe, re-read your latest messages first; "+
			"session sub-agents are lost, wait for them. Include your role and mandate, posture, durable human instructions, active workstreams with exact references (thread, document, deliverable, PR or branch), running watchers and tasks to re-attach, delegated sessions and workspaces, open discussions with established facts and pending approvals, current state (done vs remaining), and the exact next action. Odea serves decisions and pinned documents: cite their numbers, never copy them; write what only you know. Do not abbreviate or skimp on details. Within %s: odea help handoff-note.",
		formatHandoffMinutes(delayMin),
	)
	const lead = "Handoff requested by "
	staticLen := utf8.RuneCountInString(lead) + utf8.RuneCountInString(fixed)
	avail := HandoffBreadcrumbMax - staticLen
	reqRunes := utf8.RuneCountInString(strings.TrimSpace(requester))
	reserveForReq := min(reqRunes, avail/2)
	prefix := handoffNoteAddresseePrefix(sessionCode, sessionRole, avail-reserveForReq)
	budget := HandoffBreadcrumbMax - utf8.RuneCountInString(prefix) - staticLen
	if budget < 1 {
		budget = 1
	}
	return prefix + lead + handoffName(requester, budget) + fixed
}

func HandoffAutoLineRequest(sessionCode, sessionRole string, contextUsed, threshold int, delayMin float64) string {
	body := fmt.Sprintf(
		"Auto handoff: your context %s exceeds the %s threshold. "+
			"Write for yourself after a memory wipe, re-read your latest messages, wait for "+
			"sub-agents. Include your role and mandate, posture, durable human instructions, active workstreams with exact references (thread, document, deliverable, PR or branch), running watchers and tasks to re-attach, delegated sessions and workspaces, open discussions with established facts and pending approvals, current state (done vs remaining), and the exact next action. Odea serves decisions and pinned documents: cite their numbers, never copy them; write what only you know. Do not abbreviate or skimp on details. Within %s: odea help handoff-note.",
		formatTokensK(contextUsed),
		formatTokensK(threshold),
		formatHandoffMinutes(delayMin),
	)
	prefix := handoffNoteAddresseePrefix(sessionCode, sessionRole, HandoffBreadcrumbMax-utf8.RuneCountInString(body))
	return TruncateBreadcrumbLine(prefix + body)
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

func HandoffHibernateLineRequest(sessionCode, sessionRole string, delayMin float64) string {
	body := fmt.Sprintf(
		"Automatic warm hibernation: idle session above context floor, put to sleep by Odea, not by a request from anyone. "+
			"Deposit your handoff note; a fresh session wakes automatically on the next message. Include your role and mandate, posture, durable human instructions, active workstreams with exact references (thread, document, deliverable, PR or branch), running watchers and tasks to re-attach, delegated sessions and workspaces, open discussions with established facts and pending approvals, current state (done vs remaining), and the exact next action. Odea serves decisions and pinned documents: cite their numbers, never copy them; write what only you know. Do not abbreviate or skimp on details. Within %s: odea help handoff-note.",
		formatHandoffMinutes(delayMin),
	)
	prefix := handoffNoteAddresseePrefix(sessionCode, sessionRole, HandoffBreadcrumbMax-utf8.RuneCountInString(body))
	return TruncateBreadcrumbLine(prefix + body)
}
