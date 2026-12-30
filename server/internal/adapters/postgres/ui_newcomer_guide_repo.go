package postgres

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"odea/server/internal/domain"
)

// loadNewcomerGuide reads what the three-step guide is decided from (the person's
// machines, their tools and decisions) and lets the domain decide. The caller has
// established that no agent has replied to the person yet.
func (r *UIRepo) loadNewcomerGuide(ctx context.Context, userID int64) (*domain.NewcomerGuide, error) {
	var facts domain.NewcomerFacts
	rows, err := r.q(ctx).Query(ctx, `
		SELECT m.id, m.name, i.tool, COALESCE(i.version, ''),
		       COALESCE(c.state, ''), i.capabilities
		FROM machines m
		LEFT JOIN installations i ON i.machine_id = m.id
		LEFT JOIN inventory_choices c
		       ON c.machine_id = i.machine_id AND c.kind = 'tool' AND c.key = i.tool
		WHERE m.owner_user_id = $1 AND m.kind = 'machine' AND m.retired_at IS NULL
		  AND NOT m.is_operator AND NOT m.is_interface
		ORDER BY m.id, i.tool
	`, userID)
	if err != nil {
		return nil, fmt.Errorf("query newcomer machines: %w", err)
	}
	defer rows.Close()
	index := map[int64]int{}
	for rows.Next() {
		var (
			machineID int64
			name      string
			tool      *string
			t         domain.NewcomerTool
			rawCaps   []byte
		)
		if err := rows.Scan(&machineID, &name, &tool, &t.Version, &t.Decision, &rawCaps); err != nil {
			return nil, fmt.Errorf("scan newcomer machine: %w", err)
		}
		idx, ok := index[machineID]
		if !ok {
			idx = len(facts.Machines)
			index[machineID] = idx
			facts.Machines = append(facts.Machines, domain.NewcomerMachine{ID: machineID, Name: name})
		}
		if tool == nil {
			continue
		}
		t.Tool = *tool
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
		facts.Machines[idx].Tools = append(facts.Machines[idx].Tools, t)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return domain.BuildNewcomerGuide(facts, domain.DefaultToolCatalog()), nil
}
