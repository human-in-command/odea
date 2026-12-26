package postgres_test

import (
	"context"
	"testing"
	"time"

	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
	"odea/server/internal/testpg"
)

// Only a disconnected tool that is still on its machine is an outage, for every reader:
// "unknown" neither raises nor clears one, and a tool removed or turned off stops being
// one without losing its row.
func TestToolOutageOnlyForADisconnectedToolStillOnItsMachine(t *testing.T) {
	pool := testpg.NewDatabase(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 24, 12, 0, 0, 0, time.UTC)

	one := func(query string, args ...any) int64 {
		t.Helper()
		var id int64
		if err := pool.QueryRow(ctx, query, args...).Scan(&id); err != nil {
			t.Fatalf("seed %q: %v", query, err)
		}
		return id
	}
	exec := func(query string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, query, args...); err != nil {
			t.Fatalf("exec %q: %v", query, err)
		}
	}
	owner := one(`INSERT INTO users (login, display_name, email, state) VALUES ('outage', 'Outage', 'outage@example.test', 'active') RETURNING id`)
	machine := one(`INSERT INTO machines (name, owner_user_id, kind, created_at) VALUES ('box', $1, 'machine', $2) RETURNING id`, owner, now)

	connections := postgres.NewOrchestrationRepo(pool)
	forYou := postgres.NewUIRepo(pool)
	sessions := postgres.NewSessionRepo(pool)

	report := func(state string) {
		t.Helper()
		var since *time.Time
		if state == "disconnected" {
			since = &now
		}
		if _, err := connections.UpsertToolConnection(ctx, domain.ToolConnection{
			MachineID: machine, Tool: "claude-code", State: state, Since: since, UpdatedAt: now,
		}); err != nil {
			t.Fatalf("report %s: %v", state, err)
		}
	}
	// declare sets the inventory of the machine's last declaration.
	declare := func(tools string) {
		t.Helper()
		exec(`UPDATE machines SET capabilities = jsonb_build_object('inventory', jsonb_build_object('tools', $2::jsonb)) WHERE id = $1`, machine, tools)
	}
	check := func(when string, want int) {
		t.Helper()
		sections, err := forYou.ListForYouSections(ctx, owner, now.Add(-48*time.Hour), now)
		if err != nil {
			t.Fatalf("%s: for you: %v", when, err)
		}
		if got := len(sections.Disconnections); got != want {
			t.Errorf("%s: For You cards = %d, want %d", when, got, want)
		}
		outages, err := sessions.ListActiveToolOutages(ctx, []int64{machine})
		if err != nil {
			t.Fatalf("%s: outages: %v", when, err)
		}
		if got := len(outages); got != want {
			t.Errorf("%s: session outages = %d, want %d", when, got, want)
		}
	}
	const installed = `[{"tool":"claude-code","state":"confirmed","installed":true}]`

	declare(installed)
	report("connected")
	report("unknown")
	check("unknown after connected", 0)
	report("disconnected")
	check("disconnected", 1)
	report("unknown")
	check("unknown after disconnected", 1)

	declare(`[{"tool":"claude-code","state":"confirmed","installed":false}]`)
	check("tool no longer installed", 0)
	declare(`[]`)
	check("tool absent from the inventory", 0)
	declare(installed)
	check("tool installed again and disconnected", 1)

	exec(`INSERT INTO inventory_choices (machine_id, kind, key, state, decided_by) VALUES ($1, 'tool', 'claude-code', 'excluded', 'outage')`, machine)
	check("tool excluded by its owner", 0)
	if n := one(`SELECT count(*) FROM tool_connections WHERE machine_id = $1`, machine); n != 1 {
		t.Errorf("the connection row must be kept, got %d", n)
	}
}
