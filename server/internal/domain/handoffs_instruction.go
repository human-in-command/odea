package domain

import (
	"fmt"
	"strings"
	"time"
)

// MentionHandoffChoice formats the explicit handoff choice (tool/model/effort/level)
// for responses and successor instructions. Returns "" when nothing was explicitly chosen.
func MentionHandoffChoice(choice *HandoffChoice) string {
	if choice == nil {
		return ""
	}
	var parts []string
	if t := strings.TrimSpace(choice.Tool); t != "" {
		parts = append(parts, "tool "+t)
	}
	if choice.Model != nil {
		m := strings.TrimSpace(*choice.Model)
		if m == "" {
			m = "tool default"
		}
		parts = append(parts, "model "+m)
	}
	if choice.Reasoning != nil {
		r := strings.TrimSpace(*choice.Reasoning)
		if r == "" {
			r = "tool default"
		}
		parts = append(parts, "effort "+r)
	}
	if f := choice.Fallback; f != nil {
		parts = append(parts, strings.ToLower(f.Line()[:1])+strings.TrimSuffix(f.Line()[1:], "."))
	} else if lvl := strings.TrimSpace(choice.Level); lvl != "" {
		parts = append(parts, "level "+lvl)
	}
	return strings.Join(parts, ", ")
}

// BuildSuccessorInstruction builds the full initial prompt delivered to the
// successor session, supporting both normal handoffs and emergency credit rescue.
func BuildSuccessorInstruction(in HandoffInstructionInput) string {
	threads := SortHandoffThreads(in.Threads)
	cites := successorThreadCites(threads)
	lines, isEmergency, cause := successorOpeningLines(in, cites)
	if isEmergency || !in.Automatic {
		lines = append(lines,
			"",
			"First, before anything else: "+successorFirstLine(threads),
			"Odea waits for this message to know you are back.",
			"The handoff note covers all your threads: what it says of one must not reach another.",
		)
	} else {
		lines = append(lines,
			"",
			"The handoff note covers all your threads: what it says of one must not reach another.",
		)
	}
	lines = append(lines, successorAloneLines(threads)...)
	lines = append(lines, successorFetchLines()...)
	lines = append(lines, successorOpenCardLines(threads)...)
	lines = append(lines, successorCorrectedCardLines(threads)...)
	lines = append(lines, successorUnreadCardLines(threads)...)
	lines = append(lines, successorStepsLines(threads)...)
	if isEmergency || strings.TrimSpace(in.HandoffNote) == "" {
		lines = append(lines, successorOpenRequestLines(threads)...)
	}
	if isEmergency {
		lines = append(lines, successorEmergencyTail(in, cause)...)
		return strings.Join(lines, "\n")
	}
	lines = append(lines, successorNormalTail(in)...)
	return strings.Join(lines, "\n")
}

func successorThreadCites(threads []HandoffThreadInventory) []string {
	citesLimit := len(threads)
	if citesLimit > HandoffThreadsMax {
		citesLimit = HandoffThreadsMax
	}
	cites := make([]string, 0, citesLimit+1)
	for _, f := range threads[:citesLimit] {
		cites = append(cites, fmt.Sprintf(`#%d "%s"`, f.ID, handoffName(f.Subject, HandoffSubjectMax)))
	}
	if len(threads) > HandoffThreadsMax {
		cites = append(cites, fmt.Sprintf("… and %d more", len(threads)-HandoffThreadsMax))
	}
	return cites
}

func successorOpeningLines(in HandoffInstructionInput, cites []string) ([]string, bool, UnavailableCause) {
	isEmergency := in.FallbackCredit || in.EmergencyCause != ""
	cause := in.EmergencyCause
	if cause == "" && isEmergency {
		cause = UnavailableCauseExhausted
	}
	var lines []string
	if isEmergency {
		lines = append(lines, fmt.Sprintf(
			"⚠️ EMERGENCY RELAUNCH — there was a cut-off (%s). You were relaunched urgently to take over from %s (triggered by %s).",
			cause.Label(), handoffName(in.OldSession, 120), handoffName(in.Requester, 120),
		))
	} else if in.Automatic {
		lines = append(lines, fmt.Sprintf(
			"Handoff brief from %s, after an automatic warm hibernation woken by a message (nobody requested it):",
			handoffName(in.OldSession, 120),
		))
	} else {
		lines = append(lines, fmt.Sprintf(
			"Handoff brief from %s, requested by %s:",
			handoffName(in.OldSession, 120), handoffName(in.Requester, 120),
		))
	}
	if len(cites) > 0 {
		lines = append(lines, "Its threads at handoff: "+strings.Join(cites, ", ")+".")
	}
	if in.Unread.Threads {
		lines = append(lines, "Its threads at handoff could not be read, nor what waits in them: "+
			"list them with `odea threads`, and what awaits you with `odea requests`.")
	}
	if in.Unread.Launched {
		lines = append(lines, fmt.Sprintf(
			"The sessions it spawned could not be read: look for those started by %s with `odea pulse`.",
			handoffName(in.OldSession, 120)))
	}
	if launchedLine := HandoffLineLaunched(in.Launched, in.LaunchedOmitted); launchedLine != "" {
		lines = append(lines, launchedLine)
	}
	if mention := MentionHandoffChoice(in.Choice); mention != "" {
		lines = append(lines, "Chosen for you at handoff: "+mention+".")
	}
	return lines, isEmergency, cause
}

func partitionAloneSharedThreads(threads []HandoffThreadInventory) ([]HandoffThreadInventory, []HandoffThreadInventory) {
	var alone, shared []HandoffThreadInventory
	for _, f := range threads {
		if f.Alone {
			alone = append(alone, f)
		} else {
			shared = append(shared, f)
		}
	}
	if len(shared) == 0 {
		shared = threads
		alone = nil
	}
	return alone, shared
}

func successorFirstLine(threads []HandoffThreadInventory) string {
	alone, shared := partitionAloneSharedThreads(threads)
	// One thread only, the last active one nobody from outside reads: what comes
	// next may speak of the other threads. Elsewhere the system line of the
	// handoff already tells the other participants.
	where := lastInsideThread(shared)
	if where == nil {
		where = lastInsideThread(alone)
	}
	if where != nil {
		return fmt.Sprintf("post one short sentence in #%d, and only there, in the language of the thread: what you do next. If #%d has been closed since, do not reopen it: post instead in the last of your threads still open (`odea threads`). If none is open, you have nothing to do: post nothing. Do not announce the handoff, a system line already does.", where.ID, where.ID)
	}
	whereText := "the last active of your threads (odea threads)"
	if len(threads) > 0 {
		whereText = fmt.Sprintf("#%d", threads[0].ID)
	}
	return fmt.Sprintf("post one short neutral sentence in %s, and only there, in the language of the thread, such as \"I am on it.\". If %s has been closed since, do not reopen it: post instead in the last of your threads still open (`odea threads`). If none is open, you have nothing to do: post nothing. People from outside may read that thread: say nothing of your other threads, of your note or of the handoff.", whereText, whereText)
}

func successorAloneLines(threads []HandoffThreadInventory) []string {
	alone, _ := partitionAloneSharedThreads(threads)
	filtered := alone[:0]
	for _, f := range alone {
		if len(f.Wakeups) == 0 {
			filtered = append(filtered, f)
		}
	}
	alone = filtered
	if len(alone) == 0 {
		return nil
	}
	lim := len(alone)
	if lim > HandoffThreadsMax {
		lim = HandoffThreadsMax
	}
	ids := make([]string, 0, lim)
	for _, f := range alone[:lim] {
		ids = append(ids, fmt.Sprintf("#%d", f.ID))
	}
	suffix := ""
	if len(alone) > HandoffThreadsMax {
		suffix = ", …"
	}
	return []string{
		"",
		fmt.Sprintf(
			"It was alone in some threads (%s%s). "+
				"Close those that are no longer needed (odea close <thread> <conclusion>), keep those you still need.",
			strings.Join(ids, ", "), suffix,
		),
	}
}

// successorFetchLines names the commands that serve a handoff's context: the
// brief carries none of it, so its size does not grow with the threads.
func successorFetchLines() []string {
	return []string{
		"",
		"## Fetch your context from Odea (none of it is copied here)",
		"- `odea threads`: your threads; `odea requests`: what awaits you.",
		"- Before working in a thread: `odea recall <thread>` (first one now, others when you start there); " +
			"not enough: `odea read <thread> -n <count>`.",
		"- Documents, pinned ones first: `odea doc <thread>`; attachments: `odea file <thread>`.",
		"- `odea whoami`: your spawned sessions still alive.",
		"Read what the work in front of you needs: a whole long thread fills your context.",
	}
}

// successorCorrectedCardLines names the cards whose answer the human
// corrected, by message number only, so that the successor follows the
// correction.
func successorCorrectedCardLines(threads []HandoffThreadInventory) []string {
	var cards []string
	for _, f := range threads {
		for _, c := range f.CorrectedCards {
			cards = append(cards, fmt.Sprintf("#%d (thread #%d)", c.MessageID, f.ID))
		}
	}
	if len(cards) == 0 {
		return nil
	}
	return []string{
		"",
		"Cards whose answer the human corrected, follow their latest message (`odea show-request <message>`): " +
			strings.Join(cards, ", ") + ".",
	}
}

// successorOpenCardLines names the questions still waiting for the human, by
// message number only, so that the successor does not ask them again.
func successorOpenCardLines(threads []HandoffThreadInventory) []string {
	var cards []string
	for _, f := range threads {
		for _, c := range f.OpenCards {
			cards = append(cards, fmt.Sprintf("#%d (thread #%d)", c.MessageID, f.ID))
		}
	}
	if len(cards) == 0 {
		return nil
	}
	return []string{
		"",
		"Questions still waiting for the human, do not ask them again (`odea show-request <message>`): " +
			strings.Join(cards, ", ") + ".",
	}
}

// successorUnreadCardLines names the threads whose cards could not be read.
func successorUnreadCardLines(threads []HandoffThreadInventory) []string {
	var open, corrected []string
	for _, f := range threads {
		if f.OpenCardsUnread {
			open = append(open, fmt.Sprintf("#%d", f.ID))
		}
		if f.CorrectedCardsUnread {
			corrected = append(corrected, fmt.Sprintf("#%d", f.ID))
		}
	}
	var lines []string
	if len(open) > 0 {
		lines = append(lines, "", "Questions still waiting for the human could not be read in "+
			citeThreadIDs(open)+": check `odea read <thread>` before asking one.")
	}
	if len(corrected) > 0 {
		lines = append(lines, "", "Answers the human corrected could not be read in "+
			citeThreadIDs(corrected)+": read their latest messages with `odea read <thread>`.")
	}
	return lines
}

func citeThreadIDs(ids []string) string {
	if len(ids) > HandoffThreadsMax {
		return strings.Join(ids[:HandoffThreadsMax], ", ") + ", …"
	}
	return strings.Join(ids, ", ")
}

const successorOpenRequestsRunes = 12000

func successorOpenRequestLines(threads []HandoffThreadInventory) []string {
	var requests []OpenRequestResume
	var unread []string
	subjects := make(map[int64]string, len(threads))
	for rank, thread := range threads {
		subjects[thread.ID] = thread.Subject
		for _, req := range thread.RequestsForMe {
			req.ThreadID, req.ThreadRank = thread.ID, rank
			requests = append(requests, req)
		}
		if thread.RequestsUnread {
			unread = append(unread, fmt.Sprintf("Open requests of thread #%d could not be read: check `odea requests --thread %d`.", thread.ID, thread.ID))
		}
	}
	if len(requests) == 0 && len(unread) == 0 {
		return nil
	}
	lines := []string{"", "## Open requests assigned to you (verbatim)",
		"Each belongs to its thread: what one says must not reach another."}
	if len(unread) > HandoffThreadsMax {
		unread = append(unread[:HandoffThreadsMax], "Other threads too: check `odea requests`.")
	}
	lines = append(lines, unread...)
	body, _, _ := RenderOpenRequestsResume(requests, successorOpenRequestsRunes-openRequestRunes(lines),
		func(threadID int64) string {
			return fmt.Sprintf(`### Thread #%d "%s"`, threadID, handoffName(subjects[threadID], HandoffSubjectMax))
		})
	return append(lines, body...)
}

// successorOriginalUnreadLines stands for the original role and brief when
// their read failed.
func successorOriginalUnreadLines(in HandoffInstructionInput) []string {
	if !in.Unread.Original {
		return nil
	}
	return []string{"", "## Original role and brief",
		"They could not be read, and what is shown of them here may not be the original: ask in the relevant thread."}
}

func successorEmergencyTail(in HandoffInstructionInput, cause UnavailableCause) []string {
	lines := []string{
		"",
		"## WARNING — emergency relaunch after cut-off (no handoff note from predecessor)",
		fmt.Sprintf("- Cause: %s.", cause.Label()),
		"- There was a cut-off and you were relaunched urgently: the previous session had no time " +
			"to write a handoff note. Odea did not summarize or guess what happened before.",
		"- Rebuild it yourself from your threads (commands above), then check local state " +
			"(`git status`, `git diff`, `git log -n 5`) before acting.",
		"- Do not redo work already committed or delivered on disk, and never guess a missing instruction — ask in the thread.",
	}
	lines = append(lines, successorOriginalUnreadLines(in)...)
	if role := strings.TrimSpace(in.OriginalRole); role != "" {
		lines = append(lines, "", "## Original role (verbatim)", role)
	}
	lastKnown := strings.TrimSpace(in.LastKnownNote)
	brief := strings.TrimSpace(in.OriginalBrief)
	if lastKnown != "" {
		lines = append(lines, successorLastKnownNoteLines(in, lastKnown)...)
	} else if brief != "" {
		lines = append(lines, "", "## Original brief from the initial launch (historical — may be superseded)", brief)
	}
	if note := strings.TrimSpace(in.HandoffNote); note != "" {
		lines = append(lines, "", "## Note provided at launch (verbatim)", note)
	}
	if lastKnown == "" && brief != "" {
		lines = append(lines, "", "Rebuild current state from your threads and local files first; do not redo finished phases or work already superseded in your threads.")
	}
	return lines
}

func successorLastKnownNoteLines(input HandoffInstructionInput, note string) []string {
	heading := "## Last known handoff note in this lineage (from an earlier handoff — before the cut-off)"
	check := "It predates the cut-off: check the messages in your threads written after it before acting."
	if input.LastKnownNoteAt != nil && !input.LastKnownNoteAt.IsZero() {
		recorded := input.LastKnownNoteAt.UTC().Format("2006-01-02 15:04 UTC")
		heading = "## Last known handoff note in this lineage (recorded " + recorded + " — before the cut-off)"
		check = "It predates the cut-off: check the messages in your threads written after " + recorded + " before acting."
	}
	return []string{"", heading, check, "", note}
}

func successorNormalTail(in HandoffInstructionInput) []string {
	lines := successorOriginalUnreadLines(in)
	if role := strings.TrimSpace(in.OriginalRole); role != "" {
		lines = append(lines, "", "## Original role (verbatim)", role)
	}
	// With a handoff note, the note is the living context: the lineage brief would only
	// invite the successor to work from a stale copy of it. It stays only when there is
	// no note to supersede it, and always on an emergency relaunch (handled above).
	if brief := strings.TrimSpace(in.OriginalBrief); brief != "" && strings.TrimSpace(in.HandoffNote) == "" {
		lines = append(lines, "", "## Original brief (verbatim)", brief)
	}
	return append(lines,
		"",
		"Next, before resuming: read the handoff note below, fetch what it relies on, answer what "+
			`awaits you, then resume "Next" (or "In progress") from the note. If there is nothing `+
			"to do, say so in one line in the relevant thread: what you are waiting for, and from whom.",
		"", "Handoff note:", "", in.HandoffNote,
		"",
		"Resume work where it left off without redoing what is already done. "+
			"If anything is unclear, ask in the relevant thread. "+
			"Before asking the human a question, check the handoff note and the latest "+
			"messages in the thread to make sure they have not already answered it.",
	)
}

// lastInsideThread returns the first thread nobody from outside reads, nil if none.
func lastInsideThread(threads []HandoffThreadInventory) *HandoffThreadInventory {
	for i := range threads {
		if !threads[i].Outside {
			return &threads[i]
		}
	}
	return nil
}

func ToolSupportsIsolation(targetTool string) bool {
	return ActiveModelCatalog().ToolSupportsIsolation(targetTool)
}

// IsolationForSuccessor returns the inherited spawn isolation ("worktree" or "").
// When toolChanged is true, isolation is kept only if targetTool supports it;
// otherwise it is purged so an unsupported flag is never forwarded across tools.
func IsolationForSuccessor(previous, targetTool string, toolChanged bool) string {
	if strings.TrimSpace(previous) != "worktree" {
		return ""
	}
	if toolChanged && !ToolSupportsIsolation(targetTool) {
		return ""
	}
	return "worktree"
}

func ToolAcceptsReasoning(targetTool, reasoning string) bool {
	return ActiveModelCatalog().ToolAcceptsReasoning(targetTool, reasoning)
}

// ReconcileModelEffort drops a reasoning level that contradicts the effort fixed
// by the model id suffix: a model such as gemini-4-neon-high already pins its
// effort, so it must never carry a separate (and conflicting) reasoning value.
func ReconcileModelEffort(model, reasoning string) string {
	suffix := ModelEffortSuffix(model)
	if suffix == "" || reasoning == "" {
		return reasoning
	}
	if !strings.EqualFold(reasoning, suffix) {
		return ""
	}
	return reasoning
}

// ResolveSuccessorModelEffort resolves the (model, reasoning) pair for a successor.
// When toolChanged is true, the previous tool's inherited model and reasoning are
// purged so tool A's settings are never forwarded to tool B; only explicit choices
// valid for targetTool are kept.
func ResolveSuccessorModelEffort(
	choice *HandoffChoice,
	inheritedModel, inheritedReasoning string,
	toolChanged bool,
	targetTool string,
) (string, string) {
	if toolChanged {
		model := ""
		if choice != nil && choice.Model != nil {
			model = strings.TrimSpace(*choice.Model)
		}
		reasoning := ""
		if choice != nil && choice.Reasoning != nil {
			cand := strings.TrimSpace(*choice.Reasoning)
			if cand != "" && ToolAcceptsReasoning(targetTool, cand) {
				reasoning = cand
			}
		}
		return model, ReconcileModelEffort(model, reasoning)
	}

	model := strings.TrimSpace(inheritedModel)
	if choice != nil && choice.Model != nil {
		model = strings.TrimSpace(*choice.Model)
	}
	reasoning := strings.TrimSpace(inheritedReasoning)
	if choice != nil && choice.Reasoning != nil {
		reasoning = strings.TrimSpace(*choice.Reasoning)
	}
	if reasoning != "" && targetTool != "" && !ToolAcceptsReasoning(targetTool, reasoning) {
		reasoning = ""
	}
	return model, ReconcileModelEffort(model, reasoning)
}

// HandoffThreadRightsInput describes one inherited open thread and the
// predecessor/successor identities during a handoff.
type HandoffThreadRightsInput struct {
	PredecessorAgentID   int64
	PredecessorSessionID int64
	SuccessorAgentID     int64
	PredecessorRole      string
	CreatedBy            int64
	CreatedSession       *int64
	MandateHolder        *int64
	MandateSession       *int64
	PredecessorStillIn   bool
}

// HandoffThreadRightsTransfer reports which thread-level rights must move to
// the successor agent and session on an inherited open thread.
type HandoffThreadRightsTransfer struct {
	TransferCreator bool
	TransferMandate bool
}

// DecideHandoffThreadRights decides whether an inherited open thread's creator
// and mandate rights transfer to the successor on a cross-agent handoff.
//
// Same-agent handoffs keep ownership on the same agent (session pointers are
// updated separately). On a cross-agent handoff, creator and mandate rights
// pass to the successor whenever the predecessor holds them directly (by
// session or creator role) or by agent with no other participant row of the
// predecessor agent remaining in the thread.
func DecideHandoffThreadRights(in HandoffThreadRightsInput) HandoffThreadRightsTransfer {
	if in.PredecessorAgentID <= 0 || in.SuccessorAgentID <= 0 || in.PredecessorAgentID == in.SuccessorAgentID {
		return HandoffThreadRightsTransfer{}
	}

	var out HandoffThreadRightsTransfer

	if in.CreatedSession != nil && in.PredecessorSessionID > 0 && *in.CreatedSession == in.PredecessorSessionID {
		out.TransferCreator = true
	} else if in.CreatedBy == in.PredecessorAgentID {
		if strings.EqualFold(strings.TrimSpace(in.PredecessorRole), string(ParticipantRoleCreator)) || !in.PredecessorStillIn {
			out.TransferCreator = true
		}
	}

	if in.MandateSession != nil && in.PredecessorSessionID > 0 && *in.MandateSession == in.PredecessorSessionID {
		out.TransferMandate = true
	} else if in.MandateHolder != nil && *in.MandateHolder == in.PredecessorAgentID && !in.PredecessorStillIn {
		out.TransferMandate = true
	}

	return out
}

// EvaluateHandoffReturn computes the return status of a completed handoff
// (returned, expected, or silent) given the successor's first post-handoff
// message timestamp (returnedAt), current time, and return deadline in minutes.
// Returns nil for non-done handoffs.
func EvaluateHandoffReturn(h Handoff, returnedAt *time.Time, now time.Time, delayMin float64) *HandoffReturnStatus {
	if h.State != HandoffStateDone || h.DoneAt == nil {
		return nil
	}
	if returnedAt != nil && !returnedAt.IsZero() {
		ts := returnedAt.UTC()
		return &HandoffReturnStatus{
			State:      HandoffReturnReturned,
			ReturnedAt: &ts,
		}
	}
	if delayMin <= 0 {
		delayMin = HandoffDefaultReturnDelayMins
	}
	deadline := h.DoneAt.UTC().Add(time.Duration(delayMin * float64(time.Minute)))
	state := HandoffReturnExpected
	if now.UTC().After(deadline) {
		state = HandoffReturnSilent
	}
	return &HandoffReturnStatus{
		State:    state,
		Deadline: &deadline,
	}
}

// HandoffReturnCooldownActive reports whether the 30-minute post-return
// anti-loop guard is still active for a successor session.
func HandoffReturnCooldownActive(returnedAt, doneAt *time.Time, now time.Time) bool {
	return EvaluateHandoffReturnCooldown(HandoffReturnCooldownInput{
		ReturnedAt: returnedAt,
		DoneAt:     doneAt,
		Now:        now,
	}).Active
}

// HandoffSoftEndShouldWait reports whether Odea should keep waiting before
// terminating a handed-off predecessor that is mid-turn (capped at 5 minutes).
func HandoffSoftEndShouldWait(inTurn bool, pendingSince *time.Time, now time.Time) bool {
	if !inTurn {
		return false
	}
	if pendingSince == nil || pendingSince.IsZero() {
		return true
	}
	return now.Before(pendingSince.Add(HandoffSoftEndMax))
}
