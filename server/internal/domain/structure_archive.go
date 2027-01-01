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
		"Restore it first, or duplicate it and work on the copy.")
}

func CheckStructureArchive(record StructureRecord, crews []CrewAtWork, reason string) *Refusal {
	switch {
	case record.ArchivedAt != nil:
		return Conflict(apiv3.CodeAlreadyDone, "This structure is already archived.", "Restore it to use it again.")
	case len(crews) > 0:
		names := make([]string, 0, len(crews))
		for _, crew := range crews {
			names = append(names, fmt.Sprintf("%q", crew.Name))
		}
		return Conflict(apiv3.CodeStructureFollowed,
			fmt.Sprintf("This structure is still followed by: %s.", strings.Join(names, ", ")),
			"Remove these crews or give them another structure, then archive it.")
	case strings.TrimSpace(reason) == "":
		return InvalidInput(apiv3.CodeReasonRequired, "A structure is archived with a reason.", "Say why it is archived.",
			apiv3.FieldProblem{Name: "reason", Problem: "A reason is required."})
	}
	return CheckStructureReason(reason)
}

func CheckStructureRestore(record StructureRecord, reason string) *Refusal {
	if record.ArchivedAt == nil {
		return Conflict(apiv3.CodeAlreadyDone, "This structure is not archived.", "Use it as it is.")
	}
	return CheckStructureReason(reason)
}
