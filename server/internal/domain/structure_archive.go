package domain

import (
	"fmt"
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

func (caller StructureCaller) CheckStructureArchive(record StructureRecord, crews []CrewAtWork, reason string) *Refusal {
	switch {
	case record.ArchivedAt != nil:
		return Conflict(apiv3.CodeAlreadyDone, "This structure is already archived.", "Restore it to use it again.")
	case len(crews) > 0:
		return Conflict(apiv3.CodeStructureFollowed,
			fmt.Sprintf("This structure is still followed by: %s.", caller.namesOf(crews)),
			"Remove these crews or give them another structure, then archive it.")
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
