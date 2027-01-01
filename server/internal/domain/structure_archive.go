package domain

import (
	"fmt"
	"slices"
	"strings"

	"odea/shared/apiv3"
)

func CheckStructureActive(record StructureRecord) *Refusal {
	if record.ArchivedAt == nil {
		return nil
	}
	return Conflict(apiv3.CodeStructureArchived, "This structure is archived: it cannot be changed, validated or installed.",
		"Ask the owner to restore it, or duplicate it and work on the copy.")
}

func CheckStructureArchive(record StructureRecord, crews, leaving []CrewAtWork, reason string) *Refusal {
	switch {
	case record.ArchivedAt != nil:
		return Conflict(apiv3.CodeAlreadyDone, "This structure is already archived.", "Restore it to use it again.")
	case len(crews) > 0:
		followed, next := "still followed by", "Remove these crews or give them another structure, then archive it."
		if slices.ContainsFunc(crews, func(crew CrewAtWork) bool { return crew.StructureID != record.ID }) {
			followed, next = "followed, or about to be followed, by", "Remove these crews, give them another structure, or cancel the change that waits, then archive it."
		}
		return Conflict(apiv3.CodeStructureFollowed, fmt.Sprintf("This structure is %s: %s.", followed, quotedCrews(slices.Concat(crews, leaving))), next)
	case len(leaving) > 0:
		return Conflict(apiv3.CodeStructureFollowed,
			fmt.Sprintf("These crews leave this structure once their seats are ready, and still follow it until then: %s.", quotedCrews(leaving)),
			"Wait until their seats are ready, or apply the change that waits, then archive it.")
	}
	return CheckStructureReason(reason)
}

func quotedCrews(crews []CrewAtWork) string {
	names := make([]string, 0, len(crews))
	for _, crew := range crews {
		names = append(names, fmt.Sprintf("%q", crew.Name))
	}
	return strings.Join(names, ", ")
}

func CheckStructureRestore(record StructureRecord, reason string) *Refusal {
	if record.ArchivedAt == nil {
		return Conflict(apiv3.CodeAlreadyDone, "This structure is not archived.", "Use it as it is.")
	}
	return CheckStructureReason(reason)
}
