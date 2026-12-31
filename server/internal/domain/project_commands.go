package domain

import (
	"strings"
	"time"

	"odea/shared/apiv3"
)

const (
	MaxReportedProjectCommandSets = 500
	maxCommandsPerProject         = 100
	maxProjectCommandBytes        = 16 << 10
	maxProjectCommandFieldBytes   = 4 << 10
)

type ProjectCommandSet struct {
	ID          int64
	MachineID   int64
	OwnerUserID int64
	Project     string
	Folder      string
	Fingerprint string
	Commands    []apiv3.ProjectCommand
	Lapsed      bool
	ApprovedAt  *time.Time
	ApprovedBy  string
	SeenAt      time.Time
}

func (s ProjectCommandSet) State() apiv3.ProjectCommandState {
	switch {
	case s.ApprovedAt != nil:
		return apiv3.ProjectCommandsApproved
	case s.Lapsed:
		return apiv3.ProjectCommandsChanged
	}
	return apiv3.ProjectCommandsPending
}

func CheckProjectCommandsEntry(entry apiv3.ProjectCommandsEntry) (apiv3.ProjectCommandsEntry, *Refusal) {
	entry.Project = CanonicalRepoPathKey(entry.Project)
	entry.Folder = CanonicalRepoPathKey(entry.Folder)
	valid := entry.Project != "" && entry.Folder != "" && len(entry.Commands) <= maxCommandsPerProject &&
		boundedText(entry.Project, maxProjectCommandFieldBytes) && boundedText(entry.Folder, maxProjectCommandFieldBytes)
	for _, command := range entry.Commands {
		valid = valid && strings.TrimSpace(command.Command) != "" &&
			boundedText(command.Command, maxProjectCommandBytes) &&
			boundedText(command.Server, maxProjectCommandFieldBytes) &&
			boundedText(command.URL, maxProjectCommandFieldBytes)
	}
	if !valid {
		return entry, InvalidInput(apiv3.CodeInvalidField, "Invalid project helper commands.",
			"Send an absolute project and folder path, and at most 100 bounded commands.")
	}
	entry.Commands = apiv3.SortedProjectCommands(entry.Commands)
	return entry, nil
}

func boundedText(text string, limit int) bool {
	return len(text) <= limit && !HoldsNUL(text)
}

func ObserveProjectCommands(known []ProjectCommandSet, seen ProjectCommandSet) (save *ProjectCommandSet, remove int64) {
	var current ProjectCommandSet
	for _, set := range known {
		if set.Folder == seen.Folder {
			current = set
		}
	}
	if len(seen.Commands) == 0 {
		return nil, current.ID
	}
	seen.ID = current.ID
	seen.Fingerprint = apiv3.ProjectCommandsFingerprint(seen.Commands)
	if current.Fingerprint == seen.Fingerprint && current.Project == seen.Project {
		current.SeenAt = seen.SeenAt
		return &current, 0
	}
	seen.Lapsed = current.Lapsed
	for _, set := range known {
		if set.Project != seen.Project || set.ApprovedAt == nil {
			continue
		}
		if set.Fingerprint == seen.Fingerprint {
			seen.Lapsed, seen.ApprovedAt, seen.ApprovedBy = false, set.ApprovedAt, set.ApprovedBy
			return &seen, 0
		}
		seen.Lapsed = true
	}
	return &seen, 0
}

type ProjectCommandDecision struct {
	Folder      string
	Fingerprint string
	Approve     bool
	DecidedBy   string
	DecidedAt   time.Time
}

func DecideProjectCommands(known []ProjectCommandSet, decision ProjectCommandDecision) ([]ProjectCommandSet, *Refusal) {
	project := ""
	for _, set := range known {
		if set.Folder == decision.Folder && set.Fingerprint == decision.Fingerprint {
			project = set.Project
		}
	}
	if project == "" {
		return nil, Conflict(apiv3.CodeStaleVersion, "The commands of this project changed since they were displayed.",
			"Reload the Machines view and read the commands again.")
	}
	var decided []ProjectCommandSet
	for _, set := range known {
		if set.Project != project || set.Fingerprint != decision.Fingerprint {
			continue
		}
		set.Lapsed, set.ApprovedAt, set.ApprovedBy = false, nil, ""
		if decision.Approve {
			set.ApprovedAt, set.ApprovedBy = &decision.DecidedAt, decision.DecidedBy
		}
		decided = append(decided, set)
	}
	return decided, nil
}
