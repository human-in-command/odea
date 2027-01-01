package domain

import (
	"fmt"
	"slices"
	"strings"

	"odea/shared/apiv3"
)

const askToRestore = "Ask the owner to restore it, or duplicate it and work on the copy."

func CheckStructureActive(record StructureRecord) *Refusal {
	if record.ArchivedAt == nil {
		return nil
	}
	return Conflict(apiv3.CodeStructureArchived, "This structure is archived: it cannot be changed, validated or installed.",
		askToRestore)
}

func (caller StructureCaller) CheckStructureArchive(record StructureRecord, crews, leaving []CrewAtWork, reason string) *Refusal {
	switch {
	case record.ArchivedAt != nil:
		next := askToRestore
		if caller.IsOwner {
			next = "Restore it to use it again."
		}
		return Conflict(apiv3.CodeAlreadyDone, "This structure is already archived.", next)
	case len(crews) > 0:
		followed, next := "still followed by", "Remove these crews or give them another structure, then archive it."
		if slices.ContainsFunc(crews, func(crew CrewAtWork) bool { return crew.StructureID != record.ID }) {
			followed, next = "followed, or about to be followed, by", "Remove these crews, give them another structure, or cancel the change that waits, then archive it."
		}
		return Conflict(apiv3.CodeStructureFollowed, fmt.Sprintf("This structure is %s: %s.", followed, caller.namesOf(slices.Concat(crews, leaving))), next)
	case len(leaving) > 0:
		return Conflict(apiv3.CodeStructureFollowed,
			fmt.Sprintf("These crews leave this structure once their seats are ready, and still follow it until then: %s.", caller.namesOf(leaving)),
			"Wait until their seats are ready, or apply the change that waits, then archive it.")
	}
	return CheckStructureReason(reason)
}

func CheckStructureRestore(record StructureRecord, reason string) *Refusal {
	if record.ArchivedAt == nil {
		return Conflict(apiv3.CodeAlreadyDone, "This structure is not archived.", "Use it as it is.")
	}
	return CheckStructureReason(reason)
}

func (caller StructureCaller) namesOf(crews []CrewAtWork) string {
	names := make([]string, 0, len(crews))
	for _, crew := range crews {
		if caller.Sees(crew) {
			names = append(names, fmt.Sprintf("%q", crew.Name))
		}
	}
	if hidden := len(crews) - len(names); hidden > 0 {
		names = append(names, fmt.Sprintf("crews you do not see (%d)", hidden))
	}
	return strings.Join(names, ", ")
}
