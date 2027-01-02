package domain

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"

	"odea/shared/apiv3"
)

func CheckStructureSave(former, next StructureSnapshot, lastVersion, baseVersion int) *Refusal {
	if baseVersion != lastVersion {
		return staleStructure(fmt.Sprintf("This change was prepared on version %d, and the structure is now at version %d.", baseVersion, lastVersion))
	}
	if former.isWrittenLike(next) {
		return Conflict(apiv3.CodeStructureUnchanged,
			fmt.Sprintf("Nothing changes from version %d of this structure.", lastVersion),
			"Change something before saving it. A position is saved on its own.")
	}
	return nil
}

func (snapshot StructureSnapshot) isWrittenLike(other StructureSnapshot) bool {
	former, next := snapshot.Structure, other.Structure
	if former.Name != next.Name || former.Purpose != next.Purpose || !maps.Equal(snapshot.Documents, other.Documents) {
		return false
	}
	before, err := json.Marshal(former.Plan)
	if err != nil {
		return false
	}
	after, err := json.Marshal(next.Plan)
	return err == nil && bytes.Equal(before, after)
}

func CheckStructureValidation(version StructureVersion, lastValidated, knownValidated int) *Refusal {
	if knownValidated != lastValidated {
		return staleStructure("Another version of this structure was validated in the meantime.")
	}
	if version.State() == StructureVersionValidated {
		return Conflict(apiv3.CodeAlreadyDone, fmt.Sprintf("Version %d is already validated.", version.Number),
			"Save a new version to change the structure.")
	}
	if !version.CanBeValidated(lastValidated) {
		return staleStructure(fmt.Sprintf("Version %d is older than version %d, which is validated.", version.Number, lastValidated))
	}
	return ValidateStructure(version.Snapshot().Structure)
}

func staleStructure(why string) *Refusal {
	return Conflict(apiv3.CodeStaleVersion, why, "Read the structure again, then make the change on its last version.")
}

func CrewMovedMeanwhile() *Refusal {
	return Conflict(apiv3.CodeStaleVersion, "This crew was given another structure in the meantime.", "Read the crew again, then make the change.")
}
