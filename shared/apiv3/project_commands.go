package apiv3

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"slices"
)

const CodeProjectCommandsNotApproved RefusalCode = "project_commands_not_approved"

type ProjectCommand struct {
	Server  string `json:"server"`
	Command string `json:"command"`
	URL     string `json:"url"`
}

func SortedProjectCommands(commands []ProjectCommand) []ProjectCommand {
	sorted := slices.Clone(commands)
	slices.SortFunc(sorted, func(left, right ProjectCommand) int {
		return cmp.Or(cmp.Compare(left.Server, right.Server),
			cmp.Compare(left.Command, right.Command), cmp.Compare(left.URL, right.URL))
	})
	return sorted
}

func ProjectCommandsFingerprint(commands []ProjectCommand) string {
	encoded, err := json.Marshal(SortedProjectCommands(commands))
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}
