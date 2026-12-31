package mcpconf

import (
	"errors"
	"slices"

	"odea/shared/apiv3"
)

type CommandGate func(folder string, commands []apiv3.ProjectCommand) error

type ApprovedServers struct{ servers []Server }

func Approve(folder string, servers []Server, gate CommandGate) (ApprovedServers, error) {
	approved := ApprovedServers{servers: slices.Clone(servers)}
	commands := ProjectCommands(approved.servers)
	if len(commands) == 0 {
		return approved, nil
	}
	if gate == nil {
		return ApprovedServers{}, errors.New("project helper commands cannot be checked for approval")
	}
	if err := gate(folder, commands); err != nil {
		return ApprovedServers{}, err
	}
	return approved, nil
}

func ProjectCommands(servers []Server) []apiv3.ProjectCommand {
	var commands []apiv3.ProjectCommand
	for _, server := range servers {
		if server.Helper != "" {
			commands = append(commands, apiv3.ProjectCommand{Server: server.Name, Command: server.Helper, URL: server.URL})
		}
	}
	return apiv3.SortedProjectCommands(commands)
}
