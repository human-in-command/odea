package domain

import (
	"fmt"
	"strings"
)

func (change StructureChangeRecord) waitingLine() string {
	line := fmt.Sprintf("Asked, and the owner decides: request #%d waits for them. %s The answer reaches you in this session.", change.ID, change.untilAnswered())
	if change.HiddenCrews > 0 {
		line += fmt.Sprintf(" It also concerns crews you may not see: %d.", change.HiddenCrews)
	}
	return line
}

func (change StructureChangeRecord) untilAnswered() string {
	switch change.Gesture {
	case CrewChangeArchive:
		return "The structure stays in use until they agree."
	case CrewChangeInstall:
		return "The crew is not installed until they agree."
	case CrewChangeEditDraft:
		return fmt.Sprintf("Crews stay on version %d until they agree.", change.BaseVersion)
	case CrewChangeValidate:
		return fmt.Sprintf("Version %d is not validated until they agree.", change.Version)
	case CrewChangeSwitchMode:
		for _, crew := range change.Crews {
			return fmt.Sprintf("The crew %q stays in %s until they agree.", crew.CrewName, crew.FormerMode)
		}
	case CrewChangeReplace:
		for _, crew := range change.Crews {
			return fmt.Sprintf("The crew %q keeps its structure until they agree.", crew.CrewName)
		}
	case CrewChangeRemove:
		for _, crew := range change.Crews {
			return fmt.Sprintf("The crew %q stays at work until they agree.", crew.CrewName)
		}
	}
	return "Nothing changes until they agree."
}

func (change StructureChangeRecord) versionLine() string {
	about := fmt.Sprintf("request #%d to have crews follow this version", change.ID)
	if change.Gesture == CrewChangeValidate {
		about = fmt.Sprintf("request #%d to validate this version", change.ID)
	}
	var line string
	switch change.State {
	case StructureChangeRefused:
		line = "The owner refused " + about + "."
	case StructureChangeClosed:
		line = "The owner closed " + about + " without an answer."
	case StructureChangeOutdated:
		line = "The " + about + " is outdated: nothing was applied."
	default:
		return "The " + about + " waits for the owner."
	}
	if change.Answer != nil && strings.TrimSpace(change.Answer.Reason) != "" {
		line += " The owner says: " + strings.TrimSpace(change.Answer.Reason)
	}
	return line
}
