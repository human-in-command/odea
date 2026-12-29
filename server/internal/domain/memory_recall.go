package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"odea/shared/apiv3"
)

type MemoryRecallBlock = apiv3.MemoryRecallBlock

// Memory recall blocks, in reading order.
const (
	MemoryRecallBlockHeader           = apiv3.MemoryRecallBlockHeader
	MemoryRecallBlockThreadDecisions  = apiv3.MemoryRecallBlockThreadDecisions
	MemoryRecallBlockProjectDecisions = apiv3.MemoryRecallBlockProjectDecisions
	MemoryRecallBlockPinnedDocuments  = apiv3.MemoryRecallBlockPinnedDocuments
	MemoryRecallBlockOpenRequests     = apiv3.MemoryRecallBlockOpenRequests
	MemoryRecallBlockMessages         = apiv3.MemoryRecallBlockMessages
	MemoryRecallBlockContinuation     = apiv3.MemoryRecallBlockContinuation
)

const MemoryRecallMaxRunes = memoryRecallBlocksRunes + memoryRecallOpenRequestsBudget

// Item counts of a recall.
const (
	MemoryRecallThreadDecisions  = 6
	MemoryRecallProjectDecisions = 5
	MemoryRecallMessages         = 6
)

// Rune budget of each block; all but the open requests add up to
// memoryRecallBlocksRunes, and what one of those leaves goes to the messages.
const (
	memoryRecallBlocksRunes            = 8000
	memoryRecallOpenRequestsBudget     = 8000
	memoryRecallHeaderBudget           = 800
	memoryRecallThreadDecisionsBudget  = 2500
	memoryRecallProjectDecisionsBudget = 1400
	memoryRecallPinnedBudget           = 500
	memoryRecallMessagesBudget         = 2500
	memoryRecallContinuationBudget     = 300
)

// Rune caps of one field.
const (
	memoryRecallSubjectRunes  = 200
	memoryRecallGoalRunes     = 400
	memoryRecallQuestionRunes = 100
	memoryRecallAnswerRunes   = 300
	memoryRecallTitleRunes    = 80
	memoryRecallMessageRunes  = 450
	memoryRecallHumanRunes    = 1000 // what a human wrote, answer or message
	memoryRecallAuthorRunes   = 60
	memoryRecallStateRunes    = 40
	memoryRecallMinClipRunes  = 16
	// Rune cap of the decision refs of the since-handoff-note line.
	memoryRecallSinceRefsRunes = 120
)

type MemoryRecallThread struct {
	ID              int64
	Subject         string
	Goal            string
	State           string
	OpenCards       []int64
	WaitingRequests []OpenRequestResume
}

// MemoryPinnedDocument is a pinned document: its size, never its content.
type MemoryPinnedDocument struct {
	ID      int64
	Title   string
	Version int
	Runes   int
}

// MemoryRecallMessage is one message of the recalled thread. Human is true
// when a human wrote it: their words get more room and are never cut without
// the line saying so.
type MemoryRecallMessage struct {
	ID      int64
	Kind    string
	At      time.Time
	Author  string
	Human   bool
	Summary string
	Content string
}

// MemoryRecallInput is what a recall is made of; the lists need no order.
// NoteSince, when set, is the deposit time of the handoff note the calling
// session took over from: the thread decisions say which ones it predates.
type MemoryRecallInput struct {
	Thread           MemoryRecallThread
	ThreadDecisions  []MemoryDecision
	ProjectDecisions []MemoryDecision
	Pinned           []MemoryPinnedDocument
	Messages         []MemoryRecallMessage
	NoteSince        *time.Time
}

// MemoryRecall is a rendered recall: Text never exceeds MemoryRecallMaxRunes,
// and Cut lists the blocks that lost a part to fit.
type MemoryRecall struct {
	Text string
	Cut  []MemoryRecallBlock
}

// memoryRecallPart is a rendered block: its lines, their size in runes (one
// newline each included), and whether anything was left out.
type memoryRecallPart struct {
	lines []string
	runes int
	cut   bool
}

// RenderMemoryRecall renders the recall of a thread under
// MemoryRecallMaxRunes: each block within its budget, the space a block leaves
// going to the messages. A cut text says so and names the command that reads
// it whole; a cut text of a human also says not to use it before reading it.
// System lines are never shown.
func RenderMemoryRecall(in MemoryRecallInput) MemoryRecall {
	threadID := in.Thread.ID
	header := renderMemoryRecallHeader(in.Thread, memoryRecallHeaderBudget)
	threadDecisions := renderMemoryRecallDecisions("Decisions in this thread, most recent first:",
		in.ThreadDecisions, MemoryRecallThreadDecisions, false, memoryRecallThreadDecisionsBudget, in.NoteSince)
	projectDecisions := renderMemoryRecallDecisions("Decisions of the same project in other threads:",
		in.ProjectDecisions, MemoryRecallProjectDecisions, true, memoryRecallProjectDecisionsBudget, nil)
	pinned := renderMemoryRecallPinned(in.Pinned, memoryRecallPinnedBudget)
	openRequests, inFull := renderMemoryRecallOpenRequests(in.Thread.WaitingRequests, memoryRecallOpenRequestsBudget)
	spare := memoryRecallHeaderBudget - header.runes +
		memoryRecallThreadDecisionsBudget - threadDecisions.runes +
		memoryRecallProjectDecisionsBudget - projectDecisions.runes +
		memoryRecallPinnedBudget - pinned.runes
	parts := map[MemoryRecallBlock]memoryRecallPart{
		MemoryRecallBlockHeader:           header,
		MemoryRecallBlockThreadDecisions:  threadDecisions,
		MemoryRecallBlockProjectDecisions: projectDecisions,
		MemoryRecallBlockPinnedDocuments:  pinned,
		MemoryRecallBlockOpenRequests:     openRequests,
	}
	// Without any cut the continuation stays empty and its budget goes to
	// the messages too.
	parts[MemoryRecallBlockMessages] = renderMemoryRecallMessages(in.Messages, inFull,
		memoryRecallMessagesBudget+spare+memoryRecallContinuationBudget)
	if cut := memoryRecallCutBlocks(parts); len(cut) > 0 {
		parts[MemoryRecallBlockMessages] = renderMemoryRecallMessages(in.Messages, inFull, memoryRecallMessagesBudget+spare)
		cut = memoryRecallCutBlocks(parts)
		parts[MemoryRecallBlockContinuation] = renderMemoryRecallContinuation(threadID, cut, memoryRecallContinuationBudget)
		return MemoryRecall{Text: joinMemoryRecallParts(parts), Cut: cut}
	}
	return MemoryRecall{Text: joinMemoryRecallParts(parts), Cut: []MemoryRecallBlock{}}
}

func memoryRecallCutBlocks(parts map[MemoryRecallBlock]memoryRecallPart) []MemoryRecallBlock {
	cut := []MemoryRecallBlock{}
	for _, b := range apiv3.AllMemoryRecallBlocks() {
		if parts[b].cut {
			cut = append(cut, b)
		}
	}
	return cut
}

func joinMemoryRecallParts(parts map[MemoryRecallBlock]memoryRecallPart) string {
	var lines []string
	for _, b := range apiv3.AllMemoryRecallBlocks() {
		lines = append(lines, parts[b].lines...)
	}
	return strings.Join(lines, "\n")
}

func renderMemoryRecallHeader(th MemoryRecallThread, budget int) memoryRecallPart {
	var f memoryRecallFields
	lines := []string{strings.TrimSpace(fmt.Sprintf("Thread #%d: %s", th.ID, f.clip(th.Subject, memoryRecallSubjectRunes)))}
	if strings.TrimSpace(th.Goal) != "" {
		lines = append(lines, "Goal: "+f.clip(th.Goal, memoryRecallGoalRunes))
	}
	if strings.TrimSpace(th.State) != "" {
		lines = append(lines, "State: "+f.clip(th.State, memoryRecallStateRunes))
	}
	if len(th.OpenCards) > 0 {
		lines = append(lines, "Open cards: "+memoryRecallRefs(th.OpenCards, budget, &f))
	}
	if len(th.WaitingRequests) > 0 {
		lines = append(lines, "Requests waiting for you: "+memoryRecallRefs(openRequestIDs(th.WaitingRequests), budget, &f))
	}
	p := fitMemoryRecallLines(lines, budget)
	p.cut = p.cut || f.cut
	return p
}

func renderMemoryRecallDecisions(title string, decisions []MemoryDecision, limit int, withThread bool, budget int, noteSince *time.Time) memoryRecallPart {
	if len(decisions) == 0 {
		return fitMemoryRecallLines([]string{title + " none."}, budget)
	}
	ds := slices.Clone(decisions)
	SortMemoryDecisions(ds)
	var f memoryRecallFields
	f.cut = len(ds) > limit
	ds = ds[:min(len(ds), limit)]
	entries := []memoryRecallEntry{{line: title, title: true}}
	if since := memoryRecallSinceNoteLine(ds, noteSince, len(decisions) > limit, &f); since != "" {
		// A title entry, like the heading above it: fitMemoryRecallEntries
		// only shortens a long human line that still follows a title run,
		// so a plain entry here would let the fitting drop that line and
		// every one after it.
		entries = append(entries, memoryRecallEntry{line: since, title: true})
	}
	for _, d := range ds {
		entries = append(entries, memoryRecallDecisionEntry(d, withThread, &f))
	}
	p := fitMemoryRecallEntries(entries, budget, &f)
	p.cut = p.cut || f.cut
	return p
}

// memoryRecallSinceNoteLine renders the line that tells a successor what its
// handoff note cannot know: the decisions answered strictly after the note
// was deposited — the exact instants are compared, so a decision taken
// minutes before the deposit is not listed even on the same day. Two
// decisions are never guessed to share a subject. When more decisions exist
// than the caller reads, the count is only a floor and says so. It returns ""
// when there is nothing to say.
func memoryRecallSinceNoteLine(decisions []MemoryDecision, noteSince *time.Time, atLeast bool, f *memoryRecallFields) string {
	if noteSince == nil {
		return ""
	}
	ids := make([]int64, 0, len(decisions))
	for _, d := range decisions {
		if d.At.After(*noteSince) {
			ids = append(ids, d.ID)
		}
	}
	if len(ids) == 0 {
		return ""
	}
	floor := ""
	if atLeast {
		floor = "at least "
	}
	return fmt.Sprintf("Since the handoff note: %s%d new decision%s (%s)",
		floor, len(ids), pluralS(len(ids)), memoryRecallRefs(ids, memoryRecallSinceRefsRunes, f))
}

func memoryRecallDecisionEntry(d MemoryDecision, withThread bool, f *memoryRecallFields) memoryRecallEntry {
	var b strings.Builder
	b.WriteString("- ")
	if withThread {
		fmt.Fprintf(&b, "thread #%d, ", d.ThreadID)
	}
	if d.Source == MemoryDecisionSourceCard {
		fmt.Fprintf(&b, "card #%d", d.ID)
	} else {
		fmt.Fprintf(&b, "register entry %d", d.ID)
	}
	b.WriteString(", " + d.At.UTC().Format(time.DateOnly))
	if d.SaidByHuman {
		b.WriteString(", by the human")
	}
	b.WriteString(": ")
	if strings.TrimSpace(d.Question) != "" {
		b.WriteString(f.clip(d.Question, memoryRecallQuestionRunes) + " → ")
	}
	head := b.String()
	if d.SaidByHuman {
		// The plain forms of these commands clip a long text themselves.
		command := fmt.Sprintf("odea decisions %d --json", d.ThreadID)
		if d.Source == MemoryDecisionSourceCard {
			command = fmt.Sprintf("odea show-request %d --json", d.ID)
		}
		return humanMemoryRecallEntry(head, d.Answer, command, f)
	}
	line := head + f.clip(d.Answer, memoryRecallAnswerRunes)
	if _, cut := foldMemoryRecallText(d.Answer, memoryRecallAnswerRunes); cut && d.Source == MemoryDecisionSourceCard {
		line += fmt.Sprintf(" · odea show-request %d", d.ID)
	}
	return memoryRecallEntry{line: line}
}

func renderMemoryRecallPinned(docs []MemoryPinnedDocument, budget int) memoryRecallPart {
	if len(docs) == 0 {
		return fitMemoryRecallLines([]string{"Pinned documents: none."}, budget)
	}
	ds := slices.Clone(docs)
	slices.SortStableFunc(ds, func(a, b MemoryPinnedDocument) int { return cmp.Compare(a.ID, b.ID) })
	var f memoryRecallFields
	lines := []string{"Pinned documents (content not included):"}
	for _, d := range ds {
		lines = append(lines, fmt.Sprintf("- document #%d %q, version %d, %d characters",
			d.ID, f.clip(d.Title, memoryRecallTitleRunes), d.Version, d.Runes))
	}
	p := fitMemoryRecallLines(lines, budget)
	p.cut = p.cut || f.cut
	return p
}

// renderMemoryRecallMessages keeps the latest non-system messages, newest
// first while space lasts, and shows them oldest first.
func renderMemoryRecallMessages(messages []MemoryRecallMessage, inFull map[int64]bool, budget int) memoryRecallPart {
	kept := make([]MemoryRecallMessage, 0, len(messages))
	for _, m := range messages {
		if m.Kind != MessageKindSystem {
			kept = append(kept, m)
		}
	}
	if len(kept) == 0 {
		return fitMemoryRecallLines([]string{"Latest messages: none."}, budget)
	}
	slices.SortStableFunc(kept, func(a, b MemoryRecallMessage) int { return cmp.Compare(b.ID, a.ID) })
	var f memoryRecallFields
	f.cut = len(kept) > MemoryRecallMessages
	kept = kept[:min(len(kept), MemoryRecallMessages)]
	title := "Latest messages, oldest first:"
	newestFirst := make([]memoryRecallEntry, 0, len(kept))
	for _, m := range kept {
		newestFirst = append(newestFirst, memoryRecallMessageEntry(m, inFull[m.ID], &f))
	}
	titleRunes := utf8.RuneCountInString(title) + 1
	body := fitMemoryRecallEntries(newestFirst, budget-titleRunes, &f)
	if len(body.lines) == 0 {
		return memoryRecallPart{cut: true}
	}
	slices.Reverse(body.lines)
	return memoryRecallPart{
		lines: append([]string{title}, body.lines...),
		runes: body.runes + titleRunes,
		cut:   body.cut || f.cut,
	}
}

// memoryRecallMessageEntry is the line of one message. A human's line shows
// their own words, never a summary of them; a request copied whole above is
// only placed.
func memoryRecallMessageEntry(m MemoryRecallMessage, copiedAbove bool, f *memoryRecallFields) memoryRecallEntry {
	head := fmt.Sprintf("- #%d %s %s: ", m.ID,
		m.At.UTC().Format("2006-01-02 15:04"), f.clip(m.Author, memoryRecallAuthorRunes))
	if copiedAbove {
		return memoryRecallEntry{line: head + "open request, in full above"}
	}
	if m.Human {
		return humanMemoryRecallEntry(head, m.Content, fmt.Sprintf("odea message %d", m.ID), f)
	}
	text := m.Summary
	if strings.TrimSpace(text) == "" {
		text = m.Content
	}
	shown, cut := foldMemoryRecallText(text, memoryRecallMessageRunes)
	f.cut = f.cut || cut
	if m.Kind == MessageKindRequest && cut {
		return memoryRecallEntry{line: head + shown + fmt.Sprintf(" · odea show-request %d", m.ID)}
	}
	return memoryRecallEntry{line: head + shown}
}

func renderMemoryRecallContinuation(threadID int64, cut []MemoryRecallBlock, budget int) memoryRecallPart {
	names := make([]string, 0, len(cut))
	commands := []string{}
	for _, b := range cut {
		names = append(names, string(b))
		var cmd string
		switch b {
		case MemoryRecallBlockHeader:
			cmd = fmt.Sprintf("odea thread %d", threadID)
		case MemoryRecallBlockThreadDecisions, MemoryRecallBlockProjectDecisions:
			cmd = "odea show-request <card>"
			if b == MemoryRecallBlockThreadDecisions {
				commands = append(commands, fmt.Sprintf("odea decisions %d", threadID))
			}
		case MemoryRecallBlockPinnedDocuments:
			cmd = fmt.Sprintf("odea doc %d <document>", threadID)
		case MemoryRecallBlockOpenRequests:
			cmd = fmt.Sprintf("odea requests --thread %d", threadID)
		case MemoryRecallBlockMessages:
			cmd = fmt.Sprintf("odea read %d", threadID)
		}
		if cmd != "" && !slices.Contains(commands, cmd) {
			commands = append(commands, cmd)
		}
	}
	lines := []string{
		"Cut to fit: " + strings.Join(names, ", ") + ".",
		"Read in full: " + strings.Join(commands, " · "),
	}
	return fitMemoryRecallLines(lines, budget)
}

// fitMemoryRecallLines keeps lines while they fit in budget, each counted
// with its newline. The first line that does not fit is clipped to the space
// left, or dropped when too little is left; nothing after it is kept.
func fitMemoryRecallLines(lines []string, budget int) memoryRecallPart {
	var p memoryRecallPart
	for _, line := range lines {
		n := utf8.RuneCountInString(line) + 1
		if p.runes+n <= budget {
			p.lines = append(p.lines, line)
			p.runes += n
			continue
		}
		if room := budget - p.runes - 1; room >= memoryRecallMinClipRunes {
			clipped := clipMemoryRecallRunes(line, room)
			p.lines = append(p.lines, clipped)
			p.runes += utf8.RuneCountInString(clipped) + 1
		}
		p.cut = true
		return p
	}
	return p
}

// memoryRecallEntry is a line to fit in a block. shorten is set for a line
// holding a human's words: it renders the line again with less of them.
type memoryRecallEntry struct {
	line    string
	title   bool // the heading of a list, not one of its items
	words   int  // runes of the human's words the line shows
	shorten func(maxRunes int) string
}

// memoryRecallIncomplete ends a line that lost a part of a human's words.
const memoryRecallIncomplete = " · incomplete, read it in full before using it: "

// memoryRecallMinHumanRunes is the least of a human's words worth showing.
const memoryRecallMinHumanRunes = 40

// humanMemoryRecallEntry is a line ending in a human's words, at most
// memoryRecallHumanRunes of them; command reads them whole.
func humanMemoryRecallEntry(head, words, command string, f *memoryRecallFields) memoryRecallEntry {
	render := func(maxRunes int) string {
		shown, cut := keepHeadAndTail(words, maxRunes)
		if cut {
			f.cut = true
			shown += memoryRecallIncomplete + command
		}
		return head + shown
	}
	shown, _ := keepHeadAndTail(words, memoryRecallHumanRunes)
	return memoryRecallEntry{
		line:    render(memoryRecallHumanRunes),
		words:   utf8.RuneCountInString(shown),
		shorten: render,
	}
}

// fitMemoryRecallEntries fits lines as fitMemoryRecallLines does, but never
// clips the end of a human's words off: the first entry of a list (the most
// recent, a title aside) shows less of them and says so, an older one is left
// out whole.
func fitMemoryRecallEntries(entries []memoryRecallEntry, budget int, f *memoryRecallFields) memoryRecallPart {
	lines := make([]string, 0, len(entries))
	used := 0
	first := true
	for _, e := range entries {
		n := utf8.RuneCountInString(e.line) + 1
		if e.shorten != nil && used+n > budget {
			f.cut = true
			if !first {
				break
			}
			for words := e.words; used+n > budget; {
				words -= used + n - budget
				if words < memoryRecallMinHumanRunes {
					return fitMemoryRecallLines(lines, budget)
				}
				e.line = e.shorten(words)
				n = utf8.RuneCountInString(e.line) + 1
			}
		}
		lines = append(lines, e.line)
		used += n
		first = first && e.title
		if used > budget {
			break
		}
	}
	return fitMemoryRecallLines(lines, budget)
}

type memoryRecallFields struct{ cut bool }

func (f *memoryRecallFields) clip(text string, maxRunes int) string {
	out, cut := foldMemoryRecallText(text, maxRunes)
	f.cut = f.cut || cut
	return out
}

const memoryRecallCutMark = " […] "

// keepHeadAndTail folds text and, when it is longer than maxRunes, keeps its
// opening and its conclusion around a visible cut, so a reader sees both how
// it starts and how it ends. The result never exceeds maxRunes runes.
func keepHeadAndTail(text string, maxRunes int) (string, bool) {
	folded, _ := foldMemoryRecallText(text, utf8.RuneCountInString(text)+2)
	runes := []rune(folded)
	if len(runes) <= maxRunes {
		return folded, false
	}
	room := maxRunes - utf8.RuneCountInString(memoryRecallCutMark)
	if room < 2 {
		return clipMemoryRecallRunes(folded, maxRunes), true
	}
	// The cut falls between words when the kept parts have a space to cut on.
	head := string(runes[:room/2])
	if i := strings.LastIndexByte(head, ' '); i > 0 {
		head = head[:i]
	}
	tail := string(runes[len(runes)-(room-room/2):])
	if i := strings.IndexByte(tail, ' '); i >= 0 {
		tail = tail[i:]
	}
	return head + memoryRecallCutMark + strings.TrimLeft(tail, " "), true
}

// foldMemoryRecallText folds every run of white space, line breaks included,
// into one space, trims both ends and cuts the result to maxRunes runes, the
// last one an ellipsis. It stops reading as soon as the result is full, so a
// huge text costs no more than a short one.
func foldMemoryRecallText(text string, maxRunes int) (string, bool) {
	var b strings.Builder
	n := 0
	space := false
	for _, r := range text {
		if unicode.IsSpace(r) {
			space = n > 0
			continue
		}
		need := 1
		if space {
			need = 2
		}
		if n+need > maxRunes {
			return closeMemoryRecallClip(b.String(), n, maxRunes), true
		}
		if space {
			b.WriteByte(' ')
			n++
			space = false
		}
		b.WriteRune(r)
		n++
	}
	return b.String(), false
}

// closeMemoryRecallClip ends a clipped text of n runes with an ellipsis,
// within maxRunes.
func closeMemoryRecallClip(text string, n, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	for n > maxRunes-1 {
		_, size := utf8.DecodeLastRuneInString(text)
		text = text[:len(text)-size]
		n--
	}
	return strings.TrimRight(text, " ") + "…"
}

// clipMemoryRecallRunes cuts text to at most maxRunes runes, the last one an
// ellipsis, never inside a rune.
func clipMemoryRecallRunes(text string, maxRunes int) string {
	n := 0
	for i := range text {
		if n == maxRunes {
			return closeMemoryRecallClip(text[:i], n, maxRunes)
		}
		n++
	}
	return text
}

// memoryRecallRefs lists ids as "#1, #2", stopping once maxRunes is passed.
func memoryRecallRefs(ids []int64, maxRunes int, f *memoryRecallFields) string {
	var b strings.Builder
	for i, id := range ids {
		if b.Len() > maxRunes {
			f.cut = true
			b.WriteString(", …")
			break
		}
		if i > 0 {
			b.WriteString(", ")
		}
		fmt.Fprintf(&b, "#%d", id)
	}
	return b.String()
}
