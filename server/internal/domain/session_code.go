package domain

import (
	"strings"
	"unicode"
)

func CanBeSessionCode(code string) bool {
	return strings.ContainsFunc(code, unicode.IsLetter)
}

type Succession struct {
	Code            string
	PredecessorRank int
}

func ChooseRelayByCode(relays []SessionDetail, machineID int64, presented SessionSecretHash) (chosen SessionDetail, unproven bool) {
	local := make([]SessionDetail, 0, len(relays))
	for _, relay := range relays {
		if relay.MachineID == machineID {
			local = append(local, relay)
		}
	}
	if len(local) == 0 {
		return relays[0], false
	}
	open := 0
	for _, relay := range local {
		if presented != "" && relay.SecretHash != "" && JudgeSessionPresentation(string(relay.SecretHash), string(presented)) == SessionPresentationAccepted {
			return relay, false
		}
		if relay.EndedAt == nil {
			open++
		}
	}
	return local[0], presented != "" && open > 1
}
