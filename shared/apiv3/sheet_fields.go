package apiv3

import "strings"

// Closed list: every field our command and the server send must be listed here,
// because unknown fields are refused, which would break our own calls.
var SheetWriteFields = []string{
	"base_version",
	"display_name",
	"lasting_knowledge",
	"mission",
	"out_of_scope",
	"project_key",
	"purpose",
	"reason",
	"references",
	"remote",
	"responsibilities",
	"status",
	"title",
	"what_to_ask",
}

var SheetWriteKnownElsewhere = map[string]string{
	"canonical_key": "it is the project's canonical key; it changes through `remote`, which carries the git remote URL",
	"context_tags":  "it belongs to a team/thread membership, not to the project sheet; it changes with the thread or its team",
}

func knownSheetWriteField(name string) bool {
	for _, f := range SheetWriteFields {
		if f == name {
			return true
		}
	}
	return false
}

func SheetWriteUnknownFields(keys []string) []string {
	seen := make(map[string]struct{}, len(keys))
	unknown := make([]string, 0, len(keys))
	for _, key := range keys {
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		if !knownSheetWriteField(key) {
			unknown = append(unknown, key)
		}
	}
	return unknown
}

func SheetWriteRefusal(unknown []string) (why, whatToDo string, fields []FieldProblem) {
	var parts []string
	for _, key := range unknown {
		if hint, elsewhere := SheetWriteKnownElsewhere[key]; elsewhere {
			parts = append(parts, key+" (changed elsewhere: "+hint+")")
			fields = append(fields, FieldProblem{
				Name:    key,
				Problem: "not a sheet field; it changes elsewhere: " + hint,
			})
		} else {
			parts = append(parts, key)
			fields = append(fields, FieldProblem{
				Name:    key,
				Problem: "not accepted by a sheet write",
			})
		}
	}
	why = "unknown sheet field(s): " + strings.Join(parts, ", ")
	whatToDo = "accepted sheet fields: " + strings.Join(SheetWriteFields, ", ")
	return why, whatToDo, fields
}
