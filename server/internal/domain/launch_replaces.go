package domain

import (
	"fmt"
	"strings"

	"odea/shared/apiv3"
)

// A replaced session whose successor once opened stays replaced for good: its work was taken over (#2749).
func ReplacementHolds(launch ActionState, successorOpened bool, result []byte) bool {
	if successorOpened {
		return true
	}
	if LaunchCompletedWithoutSession(string(launch), result) {
		return false
	}
	return launch != ActionStateFailed && launch != ActionStateCancelled && launch != ActionStateRejected
}

type RoleHolder struct {
	SessionID       int64
	Code            string
	Paused          bool
	Replaced        bool
	LaunchedByAgora bool
}

type RoleTakeover struct {
	Role      string
	Replaces  string
	Confirmed bool
}

func CheckRoleTakeover(take RoleTakeover, holders []RoleHolder) (int64, *Refusal) {
	replaces := strings.TrimSpace(take.Replaces)
	for _, holder := range holders {
		if !holder.Paused || holder.Replaced {
			continue
		}
		if replaces != "" {
			if strings.EqualFold(holder.Code, replaces) {
				return holder.SessionID, nil
			}
			continue
		}
		if !take.Confirmed && holder.LaunchedByAgora {
			return 0, PreFlightRequired(
				apiv3.CodePausedSessionHoldsRole,
				fmt.Sprintf("Session %s already holds the role %s in this thread. It is paused because no subscription can serve it now, and Odea will relaunch it by itself as soon as one can: two sessions would then do the same work.", holder.Code, take.Role),
				fmt.Sprintf("If the new session takes over its work, retry with --replaces %s. To keep both, retry with --confirm-paused-role.", holder.Code),
			)
		}
	}
	if replaces == "" {
		return 0, nil
	}
	return 0, Conflict(
		apiv3.CodeReplacedSessionNotPaused,
		fmt.Sprintf("Session %s cannot be replaced: it is not a paused session of this thread with the role %s.", replaces, take.Role),
		"Name the paused session of this thread that holds this role, or remove --replaces.",
	)
}
