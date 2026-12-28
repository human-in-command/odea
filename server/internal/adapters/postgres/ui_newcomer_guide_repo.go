package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"odea/server/internal/domain"
)

// loadNewcomerGuide reads what the three-step guide is decided from (the person's
// machines, their tools and decisions, whether an agent has replied) and lets the domain
// decide. It returns nil once an agent has replied.
func (r *UIRepo) loadNewcomerGuide(ctx context.Context, userID int64) (*domain.NewcomerGuide, error) {
	var facts domain.NewcomerFacts
	// An agent replied: a message written by a non-human agent in a thread one of the
	// person's human agents takes part in.
	if err := r.q(ctx).QueryRow(ctx, `
		SELECT EXISTS (
		  SELECT 1
		  FROM messages m
		  JOIN agents au ON au.id = m.author_agent AND au.agent_type <> 'human'
		  JOIN thread_participants tp ON tp.thread_id = m.thread_id
		  JOIN agents ah ON ah.id = tp.agent_id AND ah.user_id = $1
		  WHERE m.kind IN ('message', 'request'))
	`, userID).Scan(&facts.AgentReplied); err != nil {
		return nil, fmt.Errorf("query newcomer agent reply: %w", err)
	}
	if facts.AgentReplied {
		return nil, nil
	}

	rows, err := r.q(ctx).Query(ctx, `
		SELECT m.id, m.name FROM machines m
		WHERE m.owner_user_id = $1 AND m.kind = 'machine' AND m.retired_at IS NULL
		  AND NOT m.is_operator AND NOT m.is_interface
		ORDER BY m.id
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("query newcomer machines: %w", err)
	}
	defer rows.Close()
	index := map[int64]int{}
	for rows.Next() {
		var (
			id   int64
			name string
		)
		if err := rows.Scan(&id, &name); err != nil {
			return nil, fmt.Errorf("scan newcomer machine: %w", err)
		}
		index[id] = len(facts.Machines)
		facts.Machines = append(facts.Machines, domain.NewcomerMachine{ID: id, Name: name})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	if len(facts.Machines) == 0 {
		return domain.BuildNewcomerGuide(facts, domain.DefaultToolCatalog()), nil
	}

	// Tools of those machines, with the owner's decision (none: ''), and their
	// capabilities decoded through domain.ReadCapabilities.
	tools, err := r.q(ctx).Query(ctx, `
		SELECT i.machine_id, i.tool, COALESCE(i.version, ''),
		       COALESCE(c.state, ''), i.capabilities
		FROM installations i
		JOIN machines m ON m.id = i.machine_id
		LEFT JOIN inventory_choices c
		       ON c.machine_id = i.machine_id AND c.kind = 'tool' AND c.key = i.tool
		WHERE m.owner_user_id = $1 AND m.kind = 'machine' AND m.retired_at IS NULL
		  AND NOT m.is_operator AND NOT m.is_interface
		ORDER BY i.machine_id, i.tool
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("query newcomer tools: %w", err)
	}
	defer tools.Close()
	for tools.Next() {
		var (
			machineID int64
			t         domain.NewcomerTool
			rawCaps   []byte
		)
		if err := tools.Scan(&machineID, &t.Tool, &t.Version, &t.Decision, &rawCaps); err != nil {
			return nil, fmt.Errorf("scan newcomer tool: %w", err)
		}
		caps := domain.ReadCapabilities(rawCaps)
		t.Absent = strings.TrimSpace(string(caps.State)) == "absent"
		if rawReason, ok := caps.Missing[domain.SpawnCapabilityKey]; ok {
			t.SpawnMissing = true
			var reason string
			if json.Unmarshal(rawReason, &reason) == nil {
				t.SpawnReason = reason
			} else if s := strings.TrimSpace(string(rawReason)); s != "" && s != "null" {
				t.SpawnReason = s
			}
		}
		t.SpawnKind = string(caps.MissingKinds[domain.SpawnCapabilityKey])
		if i, ok := index[machineID]; ok {
			facts.Machines[i].Tools = append(facts.Machines[i].Tools, t)
		}
	}
	if err := tools.Err(); err != nil {
		return nil, err
	}
	return domain.BuildNewcomerGuide(facts, domain.DefaultToolCatalog()), nil
}
