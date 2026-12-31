package connector

import (
	"encoding/json"
	"fmt"
	"slices"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/mcpconf"
	"odea/shared/apiv3"
)

const (
	projectCommandsRoute = "/api/v3/connector/project-commands"
	maxReportedProjects  = 500
)

type commandGated interface {
	WireCommandGate(gate mcpconf.CommandGate)
}

func (c *Connector) ProjectCommandGate(folder string, commands []apiv3.ProjectCommand) error {
	entry, err := c.commandEntry(folder, commands)
	var verdicts []apiv3.ProjectCommandsVerdict
	if err == nil {
		verdicts, err = c.sendProjectCommands([]apiv3.ProjectCommandsEntry{entry})
	}
	if err != nil {
		return contract.NewProjectCommandsRefusal(fmt.Sprintf(
			"the helper commands of %s/.mcp.json could not be checked for approval (%v): "+
				"nothing was run; check that Odea is reachable and up to date", folder, err))
	}
	fingerprint := apiv3.ProjectCommandsFingerprint(commands)
	for _, verdict := range verdicts {
		if verdict.State == apiv3.ProjectCommandsApproved && verdict.Fingerprint == fingerprint {
			return nil
		}
	}
	return contract.NewProjectCommandsRefusal(fmt.Sprintf(
		"the helper commands of %s/.mcp.json are not approved: "+
			"the machine owner reads and approves them in the Machines view", folder))
}

func (c *Connector) commandEntry(folder string, commands []apiv3.ProjectCommand) (apiv3.ProjectCommandsEntry, error) {
	project, err := machine.ResolveProject(folder, c.ProjectRules())
	if err != nil {
		return apiv3.ProjectCommandsEntry{}, err
	}
	return apiv3.ProjectCommandsEntry{Project: project.Root, Folder: machine.RealPath(folder), Commands: commands}, nil
}

func (c *Connector) sendProjectCommands(entries []apiv3.ProjectCommandsEntry) ([]apiv3.ProjectCommandsVerdict, error) {
	raw, err := c.callRaw("POST", projectCommandsRoute, apiv3.ProjectCommandsReport{Projects: entries})
	if err != nil {
		return nil, err
	}
	var response apiv3.ProjectCommandsVerdicts
	if err := json.Unmarshal(raw, &response); err != nil {
		return nil, fmt.Errorf("unreadable answer: %w", err)
	}
	return response.Verdicts, nil
}

func (c *Connector) declareProjectCommands() {
	entries := c.projectCommandEntries()
	declaring := map[string]bool{}
	for _, entry := range entries {
		if len(entry.Commands) > 0 {
			declaring[entry.Folder] = true
		}
	}
	c.mu.Lock()
	previous := c.commandFolders
	c.mu.Unlock()
	if len(declaring) == 0 && len(previous) == 0 {
		return
	}
	if _, err := c.sendProjectCommands(entries); err != nil {
		c.Journal(fmt.Sprintf("project helper commands not declared: %v", err))
		return
	}
	c.mu.Lock()
	c.commandFolders = declaring
	c.mu.Unlock()
}

func (c *Connector) projectCommandEntries() []apiv3.ProjectCommandsEntry {
	var entries []apiv3.ProjectCommandsEntry
	seen := map[string]bool{}
	for _, folder := range c.approvedProjectFolders() {
		read, err := mcpconf.ReadProjectFile(folder)
		if err != nil || len(entries) >= maxReportedProjects {
			continue
		}
		commands := mcpconf.ProjectCommands(read.Servers)
		if commands == nil {
			commands = []apiv3.ProjectCommand{}
		}
		entry, err := c.commandEntry(folder, commands)
		if err != nil || seen[entry.Folder] {
			continue
		}
		seen[entry.Folder] = true
		entries = append(entries, entry)
	}
	return entries
}

func (c *Connector) approvedProjectFolders() []string {
	c.mu.Lock()
	var candidates []string
	for key, state := range c.choices["repositories"] {
		if state == "confirmed" {
			candidates = append(candidates, key)
		}
	}
	for _, repos := range c.repos {
		for _, repo := range repos.detail {
			if !repo.ToApprove {
				candidates = append(candidates, repo.Path)
			}
		}
	}
	c.mu.Unlock()
	slices.Sort(candidates)
	return slices.Compact(candidates)
}
