package domain

import (
	"fmt"
	"slices"
	"strings"

	"odea/shared/apiv3"
)

func CheckStructureRequestReason(reason string) *Refusal {
	if strings.TrimSpace(reason) != "" {
		return nil
	}
	const why = "This change goes to the owner, who needs a reason to answer."
	return InvalidInput(apiv3.CodeInvalidField, why, "Say which fact justifies it, and what you do not know.",
		apiv3.FieldProblem{Name: "reason", Problem: why})
}

func CheckStructureAnswerer(editor StructureEditor) *Refusal {
	if editor.SessionID == nil {
		return nil
	}
	return Forbidden(apiv3.CodeNotOwner, "Only the owner answers a request about a structure.", "Wait for the answer: it reaches you in this session.")
}

func (caller StructureCaller) CheckApplyNow(isNow bool) *Refusal {
	if !isNow || caller.IsOwner {
		return nil
	}
	return Forbidden(apiv3.CodeNotOwner, "Only the owner applies a change without waiting for the seats.", "Leave it out: the change waits until the seats concerned are ready.")
}

func CheckStructureRequestAnswer(state StructureChangeState) *Refusal {
	if state == StructureChangePending {
		return nil
	}
	return Conflict(apiv3.CodeAlreadyResolved, fmt.Sprintf("This request is already %s.", state), "Nothing to answer: refresh For You.")
}

func OutdatedStructureRequest() *Refusal {
	return staleStructure("The structure changed since this request was made: nothing is applied, and the request is closed.")
}

func (change StructureChangeRecord) StillStands(target StructureRecord, crews map[int64]Crew) bool {
	if target.ArchivedAt != nil {
		return false
	}
	switch change.Gesture {
	case CrewChangeEditDraft:
		return target.LastValidated == 0 && target.LastVersion == change.Version && target.FollowedVersion() == change.BaseVersion
	case CrewChangeValidate:
		if target.LastValidated >= change.Version {
			return false
		}
		if change.BaseVersion == 0 {
			return target.LastValidated == 0
		}
		return target.FollowedVersion() == change.BaseVersion
	case CrewChangeInstall:
		return target.FollowedVersion() == change.Version
	case CrewChangeReplace:
		return target.FollowedVersion() == change.Version && change.findsItsCrews(crews)
	case CrewChangeRemove:
		return change.findsItsCrews(crews)
	case CrewChangeArchive:
		return target.LastVersion == change.Version
	case CrewChangeSwitchMode:
		return change.findsItsCrews(crews) && change.findsItsModes(crews)
	}
	return false
}

func (change StructureChangeRecord) findsItsModes(crews map[int64]Crew) bool {
	return !slices.ContainsFunc(change.Crews, func(touched StructureChangeCrew) bool {
		return crews[touched.CrewID].Mode != touched.FormerMode
	})
}

func (change StructureChangeRecord) findsItsCrews(crews map[int64]Crew) bool {
	return !slices.ContainsFunc(change.Crews, func(touched StructureChangeCrew) bool {
		crew, known := crews[touched.CrewID]
		return !known || crew.RemovedAt != nil || crew.StructureID != touched.FormerStructureID || crew.Version != touched.FormerVersion
	})
}

func (change StructureChangeRecord) competesWith(other StructureChangeRecord) bool {
	switch change.Gesture {
	case CrewChangeEditDraft, CrewChangeValidate:
		return other.StructureID == change.StructureID && (other.Gesture == CrewChangeEditDraft || other.Gesture == CrewChangeValidate)
	case CrewChangeArchive:
		return other.StructureID == change.StructureID && other.Gesture == CrewChangeArchive
	case CrewChangeInstall:
		return other.StructureID == change.StructureID && other.Setup != nil && change.Setup != nil &&
			sameOptionalID(other.Setup.RepositoryID, change.Setup.RepositoryID)
	case CrewChangeReplace, CrewChangeRemove, CrewChangeSwitchMode:
		if other.Gesture != CrewChangeReplace && other.Gesture != CrewChangeRemove && other.Gesture != CrewChangeSwitchMode {
			return false
		}
		return slices.ContainsFunc(change.Crews, func(touched StructureChangeCrew) bool {
			return slices.ContainsFunc(other.Crews, func(asked StructureChangeCrew) bool { return asked.CrewID == touched.CrewID })
		})
	}
	return false
}

func sameOptionalID(first, second *int64) bool {
	if first == nil || second == nil {
		return first == second
	}
	return *first == *second
}

func (caller StructureCaller) ReplacesRequests(asked StructureChangeRecord, pending []StructureChangeRecord) ([]int64, *Refusal) {
	var replaced []int64
	for _, other := range pending {
		switch {
		case !asked.competesWith(other):
		case caller.isOneOf(other.AuthorSessionID) || other.AuthorIsGone:
			replaced = append(replaced, other.ID)
		default:
			who := "another agent"
			if other.Author != nil && other.Author.Agent != "" {
				who = fmt.Sprintf("%s#%s", other.Author.Agent, other.Author.SessionCode)
			}
			return nil, Conflict(apiv3.CodeStructureRequestPending,
				fmt.Sprintf("A request from %s about the same change already waits for the owner.", who),
				"Wait for its answer, then ask again if your change is still needed.").WithDetail("request_id", other.ID)
		}
	}
	return replaced, nil
}

func CheckStructureRequestChanges(change StructureChangeRecord, lastValidated int, comparison StructureComparison) *Refusal {
	asksNothing := change.Gesture == CrewChangeEditDraft || (change.Gesture == CrewChangeValidate && lastValidated > 0)
	if !asksNothing || len(comparison.Changes) > 0 {
		return nil
	}
	return Conflict(apiv3.CodeStructureUnchanged, "Nothing changes for the crews: there is nothing to ask the owner.",
		"Change something, or leave the structure as it is.")
}

func (change StructureChangeRecord) LineToAuthor(structureName string, isArchived bool) string {
	if change.State == StructureChangeOutdated && isArchived {
		return change.lineOfArchived(structureName)
	}
	about := fmt.Sprintf("your request #%d about the structure %q", change.ID, structureName)
	var line string
	switch change.State {
	case StructureChangeApplied:
		line = fmt.Sprintf("The owner accepted %s: %s.", about, change.whatWasApplied())
		if change.waitsSomewhere() {
			line = fmt.Sprintf("The owner accepted %s. In crews where it takes something from a held seat, it applies once the seats concerned are ready.", about)
		}
	case StructureChangeRefused:
		line = fmt.Sprintf("The owner refused %s: nothing was applied.", about)
	case StructureChangeClosed:
		line = fmt.Sprintf("The owner closed %s without an answer: nothing was applied. You may ask again.", about)
	default:
		return fmt.Sprintf("The structure changed since %s: nothing was applied, and the request is closed. Read the structure again before you ask again.", about)
	}
	if change.Answer != nil && strings.TrimSpace(change.Answer.Reason) != "" {
		line += " The owner says: " + strings.TrimSpace(change.Answer.Reason)
	}
	return line
}

func (change StructureChangeRecord) waitsSomewhere() bool {
	return slices.ContainsFunc(change.Crews, func(touched StructureChangeCrew) bool { return touched.State == CrewChangeWaiting })
}

func (change StructureChangeRecord) lineOfArchived(structureName string) string {
	closed := fmt.Sprintf("The structure %q is archived: your request #%d is closed", structureName, change.ID)
	if change.Gesture == CrewChangeArchive {
		return closed + "."
	}
	return closed + ", and nothing was applied. Ask the owner to restore it, or duplicate it and work on the copy."
}

func (change StructureChangeRecord) whatWasApplied() string {
	switch change.Gesture {
	case CrewChangeInstall:
		return "the crew is installed"
	case CrewChangeEditDraft:
		return fmt.Sprintf("its crews now follow version %d, which stays a draft", change.Version)
	case CrewChangeValidate:
		return fmt.Sprintf("version %d is validated, and its crews follow it", change.Version)
	case CrewChangeReplace:
		return "the crew now follows this structure"
	case CrewChangeRemove:
		return "the crew is removed"
	case CrewChangeArchive:
		return "the structure is archived"
	case CrewChangeRestore:
		return "the structure is restored"
	case CrewChangeSwitchMode:
		if len(change.Crews) > 0 {
			return fmt.Sprintf("the crew %q is now in %s mode", change.Crews[0].CrewName, change.Crews[0].Mode)
		}
	}
	return "it applies now"
}
