package localserver

import (
	"slices"
	"strings"
)

type processIdentity struct {
	program string
	args    []string
}

var (
	serverIdentity     = processIdentity{program: "odea-server"}
	postgresIdentity   = processIdentity{program: "postgres"}
	supervisorIdentity = processIdentity{args: []string{"server", "run"}}
)

func (i processIdentity) matches(argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	if i.program != "" {
		base := argv[0][strings.LastIndexAny(argv[0], `/\`)+1:]
		if strings.TrimSuffix(strings.ToLower(base), ".exe") != i.program {
			return false
		}
	}
	return len(argv) > len(i.args) && slices.Equal(argv[1:1+len(i.args)], i.args)
}
