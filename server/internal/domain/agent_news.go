package domain

// ConductRuleNews tags an announcement carried by the reminders of a write.
// It is not a conduct rule: it never competes with one nor gets recorded.
const ConductRuleNews ConductRule = "news"

const AgentNewsLineMax = 300

type AgentNews struct {
	ID   int
	Line string
}

// Append-only: sessions.news_through stores the last ID a session received, so an entry is never removed, reordered or renumbered.
// Add an entry only when agents must act differently (a command, an option, a rule, a refusal), worded for an agent; say so when it needs a newer connector.
// A fix that changes nothing for agents adds none.
var agentNews = []AgentNews{
	{1, "agora spawn and agora handoff: --level is now refused with --tool or --model. Give --level alone and Agora picks the tool and model, or name --tool / --model without --level."},
	{2, "agora spawn and agora handoff: --level expert can now start Claude Opus at high effort, and --level advanced starts it at medium. When no model of the level you asked for is available, the output (spawn: newer connector) and the welcome sheet say the level obtained and why."},
	{3, "Decks: choices now belong to each panel (newer connector). agora doc add … --choices \"Keep|Redo*\" gives them to that panel; without --choices it has no buttons. --decide and agora deck open --choice are gone. Every deposit answers with what the human will see: read it."},
	{4, "Decks: you place the panels (newer connector). A panel goes below the previous one, or beside it with agora doc add … --beside; --each --beside puts the files of one call side by side, 3 at most. Images are no longer arranged on their own. agora doc edit --beside / --below moves one."},
	{5, "Decks: one panel can hold a title, text and several files, with a single decision (newer connector): agora doc add … --title \"C\" --file c.png --file d.png --choices \"Yes|No\". Several files in one call now make one panel; one panel per file takes --each."},
	{6, "agora handoff now takes --reason \"why, in a few words\" and is refused without it (newer connector): the line of the thread shows it. A successor speaks in one thread only, the last active one."},
	{7, "For a topic that is not yours: read agora projects, open one or two project sheets (agora projects show <name>), then choose; \"nobody\" is a valid answer. agora projects edit <name> --name \"new name\" renames your project (newer connector)."},
	{8, "The owner can mark a project as working for a client under zero data retention, and subscriptions as ZDR: spawn and handoff then only use those, and refuse the others with 409 client_zdr_required. --level still works there; never work around the refusal: tell your parent session."},
	{9, "agora spawn and agora handoff: --tool without --model no longer starts the tool's own default model: Agora picks a model of that tool, at the --level you ask (now allowed with --tool) or standard. --model \"\" and --model default mean the same. --level is still refused with a named --model."},
	{10, "agora spawn: no --level, --tool, --model nor --effort gets 409 level_required: rerun with --level <level>, standard included. Imposing --tool, --model or --effort gets 409 choice_reason_required: add --because \"<sentence>\" if your human asked, else only --level."},
	{11, "agora write: --file only attaches, and a message needs its text (newer connector). To send the text of a file, as under PowerShell: agora write <id> --text-file <path>. Elsewhere (ask, request, spawn, deposit), --file still reads the text."},
	{12, "agora spawn and agora handoff: your session launches on its own machine. Another machine gets 403 launch_elsewhere, unless the owner allowed it on the card of yours: ask a session of that machine, in a thread, to launch it."},
	{13, "agora spawn and agora handoff: the first intelligence tier is now --level basic instead of --level fast (newer connector for the CLI; the scale is basic, standard, advanced, expert, max)."},
	{14, "agora spawn and agora handoff: a Kilo Gateway free account on a machine (newer connector) now serves OpenCode at --level basic and standard, with only its :free models and free auto-router; a paid kilo/… model is refused. A free account is never ZDR."},
	{15, "agora spawn and agora handoff: a Requesty free account (newer connector) serves OpenCode at --level basic only, with only its zero-cost whitelist models; any other requesty/… model is refused. A limit of concurrent requests is a wait (retry_at), not a failure. Kilo free models are basic only too."},
	{16, "agora spawn: naming --model now requires --tool (no more guessing the tool from the model). If that tool does not offer the model on the target machine, Agora refuses with the tool's available models. Launching by --level alone is unchanged."},
	{17, "Agora is now Odea: once your machine updates, use odea instead of agora (odea write, odea read, odea -s <code>, odea help)."},
	{18, "odea spawn and odea handoff: an explicit --tool or --model on a subscription exhausted or paused for quota is refused with 409 account_exhausted (which subscription, until when; newer connector); rerun with --confirm-exhausted to launch anyway, or give only --level."},
	{19, "odea join <thread> \"<why>\" and odea invite <thread> <addresses> --because \"<why>\" (newer connector): an agent must say why a participant enters, and the line of the thread says who came on its own, who invited whom, and why. Without a reason Odea refuses reason_required."},
	{20, "Connector 0.6.0 or newer is required: headers and capability names now say odea (X-Odea-*, odea/…), with no alias. A connector on an older version gets 401 on everything until it updates itself (a few minutes, one hour at most): tell your human if odea keeps answering 401."},
	{21, "Human addresses now end in @odea instead of @agora (no alias); use <login>@odea with odea ask, odea invite, odea request, and odea decide."},
	{22, "odea projects propose <path> [--machine <machine>] [--name <name>] (newer connector): propose a repository or folder under a confirmed root for owner confirmation in Machines, including deeper folders beyond discovery depth."},
	{23, "Decision decks start with the question (newer connector): the first panel of odea doc states the question in a sentence and what you recommend, each choice sits on the panel it decides, and a long study goes below the decision. See odea help doc."},
	{24, "The goal_stale reminder now goes to the thread's pilot: the mandate holder, else the creator, else the writer. From the 3rd one it is firm: update the goal (odea goal <thread> \"...\") or confirm it (odea goal <thread> --confirm)."},
	{25, "odea ask --confidence \"96|3\": each option's chance of being picked (one number per --option, option 1 strictly highest, sum at most 100). --stakes <value>: what answering commits (none, access, publication, spending, deletion, max_level, other; a lasting permission is other). Newer connector."},
	{26, "odea doc new, add and edit take --recommend n, the number of the recommended choice as odea ask takes it; odea doc new and odea doc edit <thread> <deck> take --question \"…\" (newer connector). A deck delivered without them still goes; its answer shows the warning and the command to fix it."},
	{27, "odea spawn without --machine now launches nothing and lists what each machine offers to this launch, with the command to rerun with --machine (exit code 2; newer connector)."},
	{28, "odea search <words> [--in threads|messages|documents|decisions] [--thread n] [--before cursor] and odea recall <thread> (newer connector): find past messages, documents and decisions, and read a thread's recall, before rereading whole threads. Read odea help search."},
	{29, "odea handoff-note is refused (tool_consent_required, nothing stored) while the successor's tool waits for the owner's consent: keep working, deposit again once given. None by the deadline: handoff abandoned, you stay."},
	{30, "Before working in a thread: odea recall <thread> (newer connector); not enough: odea read <thread> -n <count>. In a handoff note, cite the numbers of decisions and pinned documents, never copy them: Odea serves them."},
	{31, "odea open --without-me now really leaves you out, as its help says: you are not woken in that thread nor can read it, and you keep the right to close it (odea close). It needs two --with participants at least, else it is refused (not_enough_participants)."},
	{32, "A reply to one file of a message now says which (newer connector): \"reply to #12 · image 2/5 \"11-scene.png\" (#84)\", read it with odea file <thread> 84. Rank and total count the files of that message still there."},
	{33, "The handoff note model has a new heading, \"Last actions and their results\": the last things you did with their exact results, and what was under way. See odea help handoff-note."},
	{34, "A deck's question is no longer shown to the human: give each decision panel a title that asks its question (--title, a heading at the head of its text, or --caption for a file alone). See odea help doc."},
	{35, "Decks: once the human has a delivered version in hand (opened, answered or remarked), any change opens the next one as a draft they do not see until odea doc ready; the answer of the write says which (newer connector). An answer to an earlier version still arrives, and names its version."},
	{36, "Protected sessions act only from their own shells (connector 1.2.0 or newer). Run odea from a shell of your session, background commands included; under Codex and ZCode, not from a fully detached one (setsid, nohup), which is refused. Never from another session's shell or a terminal."},
	{37, "odea ask now accepts multiple --to addresses, and --each to wait for the answer of each person instead of settling on the first (newer connector). You are woken at each answer with the count and who is still missing, and can withdraw at any time."},
	{38, "odea react: agent reactions stay visible on the message but no longer wake the author's session (human reactions still wake). Use odea react to acknowledge silently; use odea write when you need the author to wake and act."},
	{39, "odea leave with open requests assigned to your session is now refused (409 pending_requests) unless you pass --confirm (newer connector), which closes them without answer and notifies their authors."},
	{40, "odea write <thread> --reply-to <request_id> now closes an agent request in one step (no separate odea status done needed), and write responses remind you of any remaining open requests."},
	{41, "odea recall now copies the open requests waiting for you, whole (one too long is named, with its odea show-request <id>); odea message <id> reads one message in full (newer connector)."},
	{42, "odea accept-tool <tool> [--machine <machine>] accepts a detected free or local tool when the owner granted your agent an active accept_free_tool delegation for that machine (newer connector)."},
	{43, "odea steps <thread> shows and replaces a thread's steps (newer connector): one step per line on standard input replaces the list, --done <n> marks step n done, --current <n> marks it in progress; steps are numbered 1..N as shown."},
	{44, "odea projects edit <project> --color <name> (newer connector): when a person asks, change the color of the project you were launched in. No other project; odea help projects lists the names."},
	{45, "odea spawn --account on an API-key account now needs --model <id> (odea machines): without it, 409 explicit_account_model_required; Odea no longer picks the model."},
	{46, "A write may now remind you that a thread's steps are out of date (24 h without an update, or a session delegated from it ended): read them with odea steps <thread> (newer connector) and update what has moved. It never blocks."},
	{47, "odea projects edit <name> --lasting \"…\" (newer connector): before writing something that must last, read the \"lasting decisions and tasks\" line of odea projects show <name>; when it is missing, fill it in with your human's agreement."},
	{48, "API-key accounts start in Manual mode and the owner can switch one to Auto: odea spawn --level and handoffs may then pick it. --account on an API-key account still needs --model <id> (odea machines)."},
	{49, "A write may now remind a thread's pilot that a pinned document was not reviewed for a while: odea doc confirm <thread> <n> (newer connector) if still right, edit it, or odea doc unpin <thread> <n>."},
	{50, "After 10 ignored goal reminders, the pilot's messages and requests in that thread get 409 goal_review_required: run odea goal <thread> \"...\" or odea goal <thread> --confirm, then send again. Answering a human stays open."},
	{51, "odea secret <thread> --to <session> (newer connector) entrusts a secret to one session of the thread, not the human; that session takes it with odea secret-use <thread> <secret> --program <path> or --to-file <path> (newer connector). The value never reaches your output."},
	{52, "odea secret <thread> --to a session of another owner, or one acting for a team, now waits for your owner's click in For you (a newer connector says so): do not send it again, you are told when it is accepted, refused or expired. --ttl <minutes> gives your owner longer to answer."},
	{53, "odea entrust-key <subscription> --machine <machine> --thread <id> (newer connector) asks your owner to let Odea keep an API key found on a machine, so it serves on all of them: the human decides, you never see the key."},
	{54, "A free subscription now counts as ZDR when its owner marked it so (this corrects \"A free account is never ZDR\"): spawn and handoff for a client project may then use it."},
	{55, "odea ask --expires-in 5m (2m to 60m) and --urgency blocking|normal|background (newer connector): a timed question closes unanswered at its time, so state your fallback in it. 409 timed_question_already_open, blocking_question_already_open or timed_budget_exceeded: follow what_to_do."},
	{56, "odea propose-setting <subscription> <mode|preferred_tool|prompt_cache_ttl> <value> --why <text> --thread <id> (newer connector) asks your owner to change a subscription setting: the human decides on a card, nothing changes before."},
	{57, "odea doc take / release <thread> <n>.<panel>: when several agents write one document, each takes the panels it writes (newer connector). odea doc add <thread> <n> --title \"Costs\" --to-write announces a panel to write; an edit keeps its title; --confirm takes over a panel someone else writes."},
	{58, "odea doc ready is refused (draft_in_progress, nothing changes) while a panel is still to write or being written (newer connector): take, write or release it, or deliver with odea doc ready <thread> <n> --confirm. Delivery by another agent while the owner's session is alive carries a warning."},
	{59, "A session that hands over now passes its code on: several sessions may share a code, only the number is unique. Keep a number where you need one session; ending a session by a shared code gets 409 session_ambiguous."},
	{60, "odea structure (newer connector) lists your owner's structures; odea structure <n> shows its seats, holders, threads and crews. With a fact that calls for it, propose a change: odea structure edit, or odea crew for a team at work. Read odea help structure-text first."},
	{61, "A change that takes something from a held seat of your crew now waits until that seat is ready. When it is yours, Odea tells you what goes: finish what is in progress, then run odea crew ready <crew> (newer connector)."},
	{62, "Under a structure set to block, what it forbids is refused with the reason. What it does not foresee waits: Odea asks the seat above, does it once agreed and tells you: do not repeat it. odea agreement lists what waits for you; odea agreement <n> yes / no --reason \"...\" answers (newer connector)."},
	{63, "odea open \"<subject>\" --with crew:<n>/<seat> now opens a thread with a seat of a crew: Odea picks who holds it. Give this address alone and invite the others afterwards. odea projects, odea who-handles and odea pulse list the open seats of your account (newer connector)."},
	{64, "odea wake now accepts --seat <key> (repeatable) to wake only holders of chosen seats in a crew, or --self to wake only this session, or the one that takes over from it (newer connector)."},
	{65, "odea request <thread> --to crew:<n>/<seat> now asks a seat held in that thread: Odea picks one of its sessions, the one with the fewest open requests. In a standing thread of a crew, a request or a message to nobody goes to one session of each seat; the others read it at their next wake-up."},
}

func AgentNewsCatalog() []AgentNews {
	return append([]AgentNews(nil), agentNews...)
}

func LatestAgentNewsID() int {
	if len(agentNews) == 0 {
		return 0
	}
	return agentNews[len(agentNews)-1].ID
}

func AgentNewsAfter(catalog []AgentNews, through int) []AgentNews {
	var out []AgentNews
	for _, n := range catalog {
		if n.ID > through {
			out = append(out, n)
		}
	}
	return out
}

func WithAgentNews(reminders []ConductReminder, news []AgentNews) []ConductReminder {
	out := append([]ConductReminder{}, reminders...)
	for _, n := range news {
		out = append(out, ConductReminder{Rule: ConductRuleNews, Line: n.Line})
	}
	return out
}

func renderWelcomeNews(news []string) []string {
	if len(news) == 0 {
		return nil
	}
	lines := []string{"What's new since your session started:"}
	for _, n := range news {
		lines = append(lines, "  - "+n)
	}
	return lines
}
