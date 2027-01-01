package domain

import (
	"fmt"
	"strings"
	"time"

	"odea/shared/apiv3"
)

func NeutralProjectNotFound(identifier any) *Refusal {
	return NotFound(
		apiv3.CodeNotFound,
		fmt.Sprintf("No project `%v`.", identifier),
		"List visible projects with GET /api/v3/projects.",
	).WithResource("repository", fmt.Sprintf("%v", identifier))
}

func CheckCollectorOnly(actor Actor) *Refusal {
	if actor.Kind != ActorMachine {
		return Forbidden(
			apiv3.CodeCollectorOnly,
			"This endpoint is reserved for the machine collector and cannot be called by an agent session.",
			"Authenticate with the machine token alone (without X-Odea-Session).",
		)
	}
	return nil
}

func CheckHumanOperatorOnly(actor Actor, code apiv3.RefusalCode, why, whatToDo string) *Refusal {
	if actor.Kind != ActorOperator || actor.UserID <= 0 {
		return Forbidden(code, why, whatToDo)
	}
	return nil
}

func IsRepositoryIgnored(ignoredKeys []string, repoRoot, cwd, repoName string) bool {
	normRoot := normalizeFSPath(repoRoot)
	normCWD := normalizeFSPath(cwd)
	base := func(p string) string {
		if idx := strings.LastIndex(p, "/"); idx >= 0 {
			return p[idx+1:]
		}
		return p
	}
	names := map[string]bool{}
	for _, n := range []string{repoName, base(normRoot), base(normCWD)} {
		n = strings.ToLower(strings.TrimSpace(n))
		if n == "" || n == "aucun" || n == "none" {
			continue
		}
		names[n] = true
	}
	for _, raw := range ignoredKeys {
		key := normalizeFSPath(raw)
		if key == "" {
			continue
		}
		if strings.Contains(key, "/") {
			kLow := strings.ToLower(key)
			for _, cand := range []string{normRoot, normCWD} {
				if cand == "" {
					continue
				}
				cLow := strings.ToLower(cand)
				if cLow == kLow || strings.HasPrefix(cLow, kLow+"/") {
					return true
				}
			}
		} else if names[strings.ToLower(key)] {
			return true
		}
	}
	return false
}

var ValidServiceStates = map[string]bool{"draft": true, "published": true, "withdrawn": true}

type TeamInfo struct {
	ID   int64
	Name string
}

type MachineLiveness struct {
	ConnectorSeenAt *time.Time
	SessionSeenAt   *time.Time
}

func IsMachineOnline(l MachineLiveness, now time.Time, connectorWindow, sessionWindow time.Duration) bool {
	if l.ConnectorSeenAt != nil && now.Sub(*l.ConnectorSeenAt) <= connectorWindow {
		return true
	}
	if l.SessionSeenAt != nil && now.Sub(*l.SessionSeenAt) <= sessionWindow {
		return true
	}
	return false
}

type AgentThreadRow struct {
	AgentID        int64
	ThreadID       int64
	State          string
	LastActivityAt time.Time
}

const (
	MachineConnectorWindow = 90 * time.Second
	MachineSessionWindow   = 180 * time.Second
)
