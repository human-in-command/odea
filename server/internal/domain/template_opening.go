package domain

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"odea/shared/apiv3"
)

type TemplateOpening struct {
	Origin     CrewThreadOrigin
	Goal       string
	Entering   []SeatedSession
	EmptySeats []string
	HasOwner   bool
	Pins       []CrewPin
	Wakeups    []Wakeup

	Addressed    AddressedSeat
	IsForOutside bool
	CrewOwner    int64
	TeamID       *int64
}

func (opener SeatedOpener) OpenFrom(key PlanThreadKey, goal string, named []int64, now time.Time) (TemplateOpening, error) {
	template := findPlanThread(opener.Version.Plan.Templates, key)
	if template.Key == "" {
		return TemplateOpening{}, opener.refuseUnknownTemplate(key)
	}
	written := TruncateRunes(FillCrewName(template.Goal, opener.Crew.Name), apiv3.GoalMaxLen)
	if refusal := checkTemplateGoal(key, written, goal); refusal != nil {
		return TemplateOpening{}, refusal
	}
	opening := TemplateOpening{
		Origin: CrewThreadOrigin{
			CrewID: opener.Crew.ID, StructureID: opener.Version.StructureID, Version: opener.Version.Number,
			Kind: StructureObjectTemplate, Key: key, OpenedBy: opener.Seat, End: template.End,
		},
		Goal: cmp.Or(written, goal), HasOwner: template.HasOwnerPresent(),
		Pins: opener.Version.PinsOf(template, opener.Documents),
	}
	for _, seat := range template.PresentSeats() {
		isThere := func(session SeatedSession) bool {
			return session.SessionID == opener.SessionID || slices.Contains(named, session.SessionID)
		}
		if slices.ContainsFunc(opener.Seated[seat], isThere) {
			continue
		}
		entering, found := leastBusy(opener.Seated[seat])
		if !found {
			empty, _ := opener.Version.Plan.seat(seat)
			opening.EmptySeats = append(opening.EmptySeats, empty.Name)
			continue
		}
		opening.Entering = append(opening.Entering, entering)
	}
	for _, wakeup := range template.Wakeups {
		opening.Wakeups = append(opening.Wakeups, wakeup.countedFrom(opener.Crew.ID, now, opener.Crew.Name))
	}
	return opening, nil
}

func (opening TemplateOpening) EmptySeatsHint() string {
	if len(opening.EmptySeats) == 0 {
		return ""
	}
	return fmt.Sprintf("Opened without %s: nobody holds this seat now. Its session may enter with `odea join` once it is there.", quotedList(opening.EmptySeats))
}

func leastBusy(sessions []SeatedSession) (SeatedSession, bool) {
	if len(sessions) == 0 {
		return SeatedSession{}, false
	}
	return slices.MinFunc(sessions, func(one, other SeatedSession) int {
		return cmp.Or(
			compareBool(one.IsStopping, other.IsStopping),
			cmp.Compare(one.OpenRequests, other.OpenRequests),
			compareBool(one.IsAway, other.IsAway),
			one.Since.Compare(other.Since),
		)
	}), true
}

func compareBool(one, other bool) int {
	switch {
	case one == other:
		return 0
	case other:
		return -1
	default:
		return 1
	}
}

func checkTemplateGoal(key PlanThreadKey, written, given string) *Refusal {
	field := apiv3.FieldProblem{Name: "goal", Problem: "does not fit the template"}
	switch {
	case written == "" && given == "":
		return InvalidInput(apiv3.CodeInvalidField, fmt.Sprintf("Template %q leaves the goal to whoever opens the thread, and none was given.", key),
			"Give a goal in one sentence.", field)
	case written != "" && given != "" && written != given:
		return InvalidInput(apiv3.CodeInvalidField, fmt.Sprintf("Template %q already sets the goal of the thread.", key),
			"Leave the goal out.", field)
	}
	return nil
}

func (opener SeatedOpener) refuseUnknownTemplate(key PlanThreadKey) *Refusal {
	seat, _ := opener.Version.Plan.seat(opener.Seat)
	var offered []string
	if seat.OpensThreads != nil && !seat.OpensThreads.isNever() {
		for _, entry := range seat.OpensThreads.Templates {
			offered = append(offered, string(entry.Template))
		}
	}
	advice := "Your seat opens no thread from a template: open the thread without one."
	if len(offered) > 0 {
		advice = "Use one of the templates your seat may open: " + quotedList(offered) + "."
	}
	return NotFound(apiv3.CodeNotFound, fmt.Sprintf("The structure of your crew has no template %q.", key), advice)
}

func RefuseTemplateWithoutSeat() *Refusal {
	return Forbidden(apiv3.CodeOutOfScope, "Only a session that holds a seat of a crew opens a thread from a template.",
		"Open the thread without a template.")
}

func RefuseTemplateMix(isWithoutMe, isForTeam bool) *Refusal {
	if !isWithoutMe && !isForTeam {
		return nil
	}
	return InvalidInput(apiv3.CodeInvalidField, "A thread opened from a template belongs to the crew of the one who opens it, who takes part in it.",
		"Leave out the team and the option that keeps you out of the thread, or open it without a template.",
		apiv3.FieldProblem{Name: "template", Problem: "cannot be combined with without_me or team_id"})
}

func quotedList(texts []string) string {
	quoted := make([]string, 0, len(texts))
	for _, text := range texts {
		quoted = append(quoted, fmt.Sprintf("%q", text))
	}
	return strings.Join(quoted, ", ")
}
