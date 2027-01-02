package domain

import (
	"fmt"
	"slices"
	"strings"
)

const structureBriefShown = 160

func RenderStructureList(records []StructureRecord) string {
	if len(records) == 0 {
		return "No structure yet. odea structure new creates one; odea help structure-text says how to write it."
	}
	lines := make([]string, 0, len(records))
	for _, record := range records {
		state := fmt.Sprintf("version %d, %s", record.LastVersion, record.State())
		if record.State() == StructureVersionDraft && record.LastValidated > 0 {
			state += fmt.Sprintf(" (version %d is validated)", record.LastValidated)
		}
		lines = append(lines, withPurpose(fmt.Sprintf("#%d %q, %s", record.ID, record.Name, state), record.Purpose))
	}
	return strings.Join(lines, "\n")
}

func withPurpose(text, purpose string) string {
	if strings.TrimSpace(purpose) == "" {
		return text
	}
	return text + ": " + purpose
}

func RenderStructureSheet(sheet StructureSheet) string {
	_, human := welcomeHumanNames(sheet.Human)
	version := sheet.Version
	lines := []string{withPurpose(fmt.Sprintf("Structure #%d %q", version.StructureID, version.Name), version.Purpose), sheet.stateLine()}
	if sheet.Record.ArchivedAt != nil {
		lines = append(lines, "This structure is archived: ask the owner to restore it, or duplicate it and work on the copy.")
	}
	if sheet.VersionRequest != nil {
		lines = append(lines, sheet.VersionRequest.versionLine())
	}
	if sheet.Missing != nil {
		lines = append(lines, fmt.Sprintf("Not ready to be put to work: %s %s", sheet.Missing.Why, sheet.Missing.WhatToDo))
	}
	lines = append(lines, "", "Seats:")
	for _, seat := range version.Plan.Seats {
		lines = append(lines, version.Plan.seatLines(seat, human)...)
	}
	lines = append(lines, sheet.threadLines("Standing threads:", version.Plan.Threads, human)...)
	lines = append(lines, sheet.threadLines("Thread templates:", version.Plan.Templates, human)...)
	lines = append(lines, sheet.crewLines()...)
	return strings.Join(append(lines, sheet.comparisonLines()...), "\n")
}

func (sheet StructureSheet) stateLine() string {
	state := fmt.Sprintf("version %d, %s", sheet.Version.Number, sheet.Version.State())
	if sheet.Record.ArchivedAt != nil {
		state += ", archived"
	}
	validated := sheet.Record.LastValidated
	if validated == 0 || validated == sheet.Version.Number {
		return state
	}
	return state + fmt.Sprintf("; version %d is validated, and crews follow it", validated)
}

func (plan StructurePlan) seatLines(seat Seat, human string) []string {
	place := "under " + string(seat.Above)
	if seat.Above == "" {
		place = "at the top"
	}
	limits := welcomeSeatLimits(seat, &WelcomeSeat{Crew: structureCrewName, Plan: plan, Seat: seat.Key}, human)
	if seat.ReinforceAt != nil {
		limits = append(limits, fmt.Sprintf("reinforced past %s per session", welcomeCounted(*seat.ReinforceAt, "open request")))
	}
	lines := []string{fmt.Sprintf("- %s %q, %s: %s", seat.Key, seat.Name, place, strings.Join(limits, " · "))}
	if brief := strings.TrimSpace(seat.Brief); brief != "" {
		lines = append(lines, "  brief: "+shortenRunes(brief, structureBriefShown))
	}
	return lines
}

func (sheet StructureSheet) threadLines(title string, threads []PlanThread, human string) []string {
	if len(threads) == 0 {
		return nil
	}
	lines := []string{"", title}
	for _, thread := range threads {
		parts := []string{thread.partiesText(PlanParticipantPresent, human)}
		if entering := thread.partiesText(PlanParticipantMayEnter, human); entering != "" {
			parts = append(parts, "may enter: "+entering)
		}
		if thread.Goal != "" {
			parts = append(parts, "goal: "+shortenRunes(thread.Goal, structureBriefShown))
		}
		if len(thread.Wakeups) > 0 {
			parts = append(parts, welcomeCounted(len(thread.Wakeups), "wake-up"))
		}
		if len(thread.Documents) > 0 {
			parts = append(parts, "pinned: "+sheet.documentsText(thread.Documents))
		}
		parts = append(parts, thread.End.text(human))
		parts = slices.DeleteFunc(parts, func(part string) bool { return part == "" })
		lines = append(lines, fmt.Sprintf("- %s %q: %s", thread.Key, thread.Name, strings.Join(parts, " · ")))
	}
	return lines
}

func (thread PlanThread) partiesText(entry PlanParticipantEntry, human string) string {
	var names []string
	for _, participant := range thread.Participants {
		if participant.Entry != entry {
			continue
		}
		name := participant.nameIn(human)
		if participant.WokenByAll {
			name += " (woken by every message)"
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

func (participant PlanParticipant) nameIn(human string) string {
	switch participant.Party {
	case PlanPartySeat:
		return string(participant.Seat)
	case PlanPartyOwner:
		return human
	case PlanPartyOwnerAgents:
		return "the other agents of " + human
	case PlanPartyOutside:
		return "the outside"
	}
	return "someone to choose"
}

func (end PlanThreadEnd) text(human string) string {
	switch end.Kind {
	case PlanThreadEndsFreely:
		return "closes freely"
	case PlanThreadEndsAfterAnswer:
		names := make([]string, 0, len(end.Seats)+1)
		for _, seat := range end.Seats {
			names = append(names, string(seat))
		}
		if end.Owner {
			names = append(names, human)
		}
		return "closes after a reply from " + strings.Join(names, ", ")
	}
	return ""
}

func (sheet StructureSheet) documentsText(keys []PlanDocumentKey) string {
	names := make([]string, 0, len(keys))
	for _, key := range keys {
		name := string(key)
		if documentID, given := sheet.Version.Documents[key]; given {
			name += fmt.Sprintf(" (document #%d, which you cannot read)", documentID)
			if title := sheet.DocumentTitles[documentID]; title != "" {
				name = fmt.Sprintf("%s (document #%d %q)", key, documentID, title)
			}
		}
		names = append(names, name)
	}
	return strings.Join(names, ", ")
}

func (sheet StructureSheet) crewLines() []string {
	if len(sheet.Crews) == 0 && sheet.HiddenCrews == 0 {
		return []string{"", "Crews: none."}
	}
	lines := []string{"", "Crews:"}
	for _, crew := range sheet.Crews {
		lines = append(lines, crew.lines()...)
	}
	if sheet.HiddenCrews > 0 {
		lines = append(lines, fmt.Sprintf("- crews you may not see: %d", sheet.HiddenCrews))
	}
	return lines
}

func (crew StructureSheetCrew) lines() []string {
	head := fmt.Sprintf("- #%d %q", crew.Crew.ID, crew.Crew.Name)
	if crew.Crew.RepositoryID != nil {
		head += fmt.Sprintf(", project #%d", *crew.Crew.RepositoryID)
	}
	status := fmt.Sprintf("%s, version %d, %s", head, crew.Crew.Version, crew.Crew.Mode)
	if crew.Crew.IsPaused() {
		status += ", paused"
	}
	lines := []string{status}
	for _, seat := range crew.Plan.Seats {
		held := "nobody"
		if holders := crew.Holders[seat.Key]; len(holders) > 0 {
			held = strings.Join(holders, ", ")
		}
		lines = append(lines, fmt.Sprintf("  %s: %s", seat.Key, held))
	}
	if crew.Crew.Waiting != nil {
		lines = append(lines, "  "+crew.Crew.Waiting.line(crew.Crew.StructureID))
	}
	if len(crew.Under) == 0 {
		return lines
	}
	lines = append(lines, fmt.Sprintf("  The load of the seats under your seat %s:", crew.OwnSeat))
	isHeld := false
	for _, load := range crew.Under {
		for _, holder := range load.Holders {
			isHeld = true
			lines = append(lines, fmt.Sprintf("  - %s, %s: %s", load.Seat, holder.Session, seatLoadText(holder.OpenRequests, holder.Load, "it is")))
		}
	}
	if !isHeld {
		lines = append(lines, "  - nobody holds them")
	}
	return lines
}

func (sheet StructureSheet) comparisonLines() []string {
	if sheet.Comparison == nil {
		return nil
	}
	if len(sheet.Comparison.Changes) == 0 {
		return []string{"", fmt.Sprintf("Compared with version %d: nothing changes for the crews.", sheet.ComparedWith)}
	}
	lines := []string{"", fmt.Sprintf("Compared with version %d:", sheet.ComparedWith)}
	for _, change := range sheet.Comparison.Changes {
		about := strings.TrimSpace(fmt.Sprintf("%s %s", change.Object, change.Key))
		if change.Field != "" {
			about += ", " + change.Field
		}
		lines = append(lines, fmt.Sprintf("- %s %s (%s)", change.Kind, about, change.Effect))
	}
	return lines
}

func RenderStructureSaved(sheet StructureSheet) string {
	version := sheet.Version
	lines := []string{fmt.Sprintf("Structure #%d %q: version %d is saved as a draft.", version.StructureID, version.Name, version.Number)}
	if sheet.Missing != nil {
		lines = append(lines, fmt.Sprintf("Not ready to be put to work: %s %s", sheet.Missing.Why, sheet.Missing.WhatToDo))
	}
	following := slices.DeleteFunc(slices.Clone(sheet.Crews), func(crew StructureSheetCrew) bool { return crew.Crew.Version != version.Number })
	var waiting []string
	for _, crew := range sheet.Crews {
		if crew.Crew.Waiting != nil {
			waiting = append(waiting, fmt.Sprintf("Crew #%d: %s", crew.Crew.ID, crew.Crew.Waiting.line(crew.Crew.StructureID)))
		}
	}
	switch {
	case sheet.Request != nil:
		lines = append(lines, sheet.Request.waitingLine())
	case sheet.Unread != nil:
		lines = append(lines, sheet.unreadLine())
	case sheet.Record.LastValidated > 0:
		line := fmt.Sprintf("Crews stay on version %d until the owner validates this one.", sheet.Record.LastValidated)
		if sheet.Missing == nil {
			line += " " + version.askValidationLine()
		}
		lines = append(lines, line)
	case len(waiting) > 0:
		lines = append(lines, waiting...)
	case len(following) > 0:
		lines = append(lines, fmt.Sprintf("It already applies to %s.", welcomeCounted(len(following), "crew")))
	case sheet.Install.Verdict == StructureVerdictYes:
		lines = append(lines, fmt.Sprintf("You may put it to work yourself: %s [--project <project>].", version.installCommand()))
	case sheet.Install.Verdict == StructureVerdictAgreement:
		lines = append(lines, fmt.Sprintf("%s Installing it asks the owner first: %s --reason \"<why>\" [--project <project>].", sheet.Install.Why, version.installCommand()))
	case sheet.Install.Verdict == StructureVerdictNo:
		lines = append(lines, strings.Join([]string{sheet.Install.Why, sheet.Install.WhatToDo, version.askValidationLine()}, " "))
	}
	if sheet.HiddenCrews > 0 {
		lines = append(lines, fmt.Sprintf("Crews you may not see: %d.", sheet.HiddenCrews))
	}
	return strings.Join(append(lines, sheet.comparisonLines()...), "\n")
}

func RenderStructureInstalled(sheet StructureSheet) string {
	if sheet.Request != nil {
		return sheet.Request.waitingLine()
	}
	shown := sheet.doneText()
	if sheet.Installed == nil {
		return shown
	}
	verb := "observes"
	if sheet.Installed.Mode == CrewBlocks {
		verb = "blocks"
	}
	header := fmt.Sprintf("The crew %q (#%d) is installed, and %s.", sheet.Installed.Name, sheet.Installed.ID, verb)
	if fillNote := renderCrewFillSummary(sheet.Fill, sheet.Version.State() == StructureVersionDraft); fillNote != "" {
		header += "\n" + fillNote
	}
	return fmt.Sprintf("%s\n\n%s", header, shown)
}

func renderCrewFillSummary(fill *CrewFillResult, isDraft bool) string {
	if fill == nil {
		if isDraft {
			return "No agent was started: this draft crew stays empty until the owner fills it."
		}
		return ""
	}
	var launched, empty []string
	for _, seat := range fill.Seats {
		label := string(seat.Seat)
		if seat.Name != "" {
			label = fmt.Sprintf("%s (%q)", seat.Seat, seat.Name)
		}
		if seat.Status == CrewFillLaunched {
			launched = append(launched, label)
			continue
		}
		empty = append(empty, fmt.Sprintf("%s: %s", label, crewFillReasonLabel(seat.Reason)))
	}
	var lines []string
	if len(launched) > 0 {
		lines = append(lines, "Seats started: "+strings.Join(launched, ", ")+".")
	}
	if len(empty) > 0 {
		lines = append(lines, "Seats left empty: "+strings.Join(empty, "; ")+".")
	}
	return strings.Join(lines, "\n")
}

func crewFillReasonLabel(reason CrewFillReason) string {
	switch reason {
	case CrewFillNoProject:
		return "no project chosen for this crew"
	case CrewFillNoMachine:
		return "no online machine available for this crew"
	case CrewFillNoAgent:
		return "no agent available within the seat levels"
	case CrewFillLevelMax:
		return "seat only accepts max level"
	case CrewFillNoPlace:
		return "no free place within structure limits"
	default:
		return "launch failed"
	}
}

func RenderCrewReady(sheet StructureSheet) string {
	return "Noted: the seat is ready.\n\n" + sheet.doneText()
}

func RenderCrewPaused(sheet StructureSheet) string {
	return "The crew is paused.\n\n" + sheet.doneText()
}

func RenderCrewResumed(sheet StructureSheet) string {
	return "The crew has resumed.\n\n" + sheet.doneText()
}

func (sheet StructureSheet) doneText() string {
	if sheet.Unread != nil {
		return sheet.unreadLine()
	}
	return RenderStructureSheet(sheet)
}

func (sheet StructureSheet) unreadLine() string {
	return fmt.Sprintf("This is done, so do not send it again. Only reading it back failed: odea structure %d shows it.", sheet.Record.ID)
}

func RenderStructureAsked(sheet StructureSheet) string {
	if sheet.Request == nil {
		return sheet.doneText()
	}
	return strings.Join(append([]string{sheet.Request.waitingLine()}, sheet.comparisonLines()...), "\n")
}

func (version StructureVersion) installCommand() string {
	return fmt.Sprintf("odea crew install %d --version %d --name \"<crew name>\"", version.StructureID, version.Number)
}

func (version StructureVersion) askValidationLine() string {
	return fmt.Sprintf("To ask for it: odea structure validate %d --version %d --reason \"<why>\".", version.StructureID, version.Number)
}
