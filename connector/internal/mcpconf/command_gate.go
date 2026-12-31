package mcpconf

import "odea/shared/apiv3"

type CommandGate func(folder string, commands []apiv3.ProjectCommand) error
