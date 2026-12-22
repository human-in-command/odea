package postgres_test

import (
	"context"
	"io/fs"
	"testing"
	"time"

	"odea/server/db/migrations"
	"odea/server/internal/adapters/postgres"
	"odea/server/internal/domain"
)

// TestCapabilitiesEnglishKeysMigration000080 upgrades a database holding French
// keys in the four `capabilities` columns, at every depth: after the migration
// they read under their English names, data keys (machine names, capability
// names) and values are left as they were, an English value wins over a French
// one, and a second run changes nothing.
func TestCapabilitiesEnglishKeysMigration000080(t *testing.T) {
	pool, _ := startTestPostgres(t)
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	if err := postgres.MigrateFromFS(ctx, pool, migrationsBefore(t, "000080_")); err != nil {
		t.Fatalf("migrate pre-000080: %v", err)
	}

	var userID, machineID, agentID, accountID, installationID, sessionID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users (login, display_name, email) VALUES ('fr-owner', 'Fr Owner', 'fr-owner@example.test') RETURNING id`).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO machines (owner_user_id, name, kind, is_operator, capabilities)
		VALUES ($1, 'fr-box', 'machine', TRUE, $2::jsonb) RETURNING id
	`, userID, `{
		"contrat": 1, "declare_le": "2026-12-02T12:00:00Z",
		"connecteur": {"version": "0.1.0", "empreinte": "abc"},
		"presentes": {"odea/host.fs.browse": {"fiabilite": "observed", "via": "connector"}},
		"machine": {"absentes": {"odea/host.fs.browse": "none"}},
		"inventaire": {
			"outils": [{"outil": "claude-code", "etat": "detecte", "installe": true}],
			"racines": [{"chemin": "/srv/work", "etat": "detecte"}],
			"comptes": [{"fournisseur": "anthropic", "libelle": "Max", "identifiant_stable": true}]
		}
	}`).Scan(&machineID); err != nil {
		t.Fatalf("seed machine: %v", err)
	}
	// The machine names "nom" and "etat" are data, not keys to rename.
	if err := pool.QueryRow(ctx, `
		INSERT INTO tool_accounts (owner_user_id, provider, label, type, key, capabilities)
		VALUES ($1, 'xai', 'Fr', 'subscription', 'fr-key-1', $2::jsonb) RETURNING id
	`, userID, `{
		"provider_libelle": "xAI", "principale": "nom",
		"recul": {"n": 2, "jusqua": "2026-12-13T11:10:00Z"},
		"postes": {
			"nom": {"cle": "k1", "outils": ["grok-build"], "etat": "confirme", "vu_le": "2026-12-12T08:00:00Z", "erreur": "refused"},
			"etat": {"cle": "old"}
		},
		"machines": {"etat": {"key": "new"}}
	}`).Scan(&accountID); err != nil {
		t.Fatalf("seed tool account: %v", err)
	}
	if err := pool.QueryRow(ctx, `
		INSERT INTO installations (machine_id, tool, capabilities)
		VALUES ($1, 'claude-code', $2::jsonb) RETURNING id
	`, machineID, `{
		"etat": "absent",
		"modeles": ["bare", {"id": "m", "fenetre": 200000, "defaut": true}],
		"depots_detail": [{"chemin": "/srv/work/demo", "nom": "demo", "a_approuver": true}],
		"ecarts": [{"consigne": "i", "lecture": "r", "quand": "w"}],
		"perimes": [{"genre": "skill", "chemin": "/s", "depot": "d", "lignes": [1], "motifs": ["old"]}]
	}`).Scan(&installationID); err != nil {
		t.Fatalf("seed installation: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO agents (machine_id, name, agent_type, repo) VALUES ($1, 'fr-agent', 'claude-code', 'example/repo') RETURNING id`, machineID).Scan(&agentID); err != nil {
		t.Fatalf("seed agent: %v", err)
	}
	// English already there: it wins, unless it is null.
	if err := pool.QueryRow(ctx, `
		INSERT INTO sessions (agent_id, code, adapter, wake_mode, capabilities)
		VALUES ($1, 'fr001', 'claude', 'push', $2::jsonb) RETURNING id
	`, agentID, `{
		"tool": "claude-code", "outil": "older", "version": "1", "declared_at": null, "declare_le": "2026-12-02T12:00:00Z",
		"poste": {"outil": "claude-code", "presentes": {"odea/session.wake.push": {}}, "absentes": {"odea/session.terminate": "no"}}
	}`).Scan(&sessionID); err != nil {
		t.Fatalf("seed session: %v", err)
	}

	if err := postgres.MigrateFromFS(ctx, pool, migrations.FS); err != nil {
		t.Fatalf("migrate 000080: %v", err)
	}

	jsonIs := func(table string, id int64, want string) {
		t.Helper()
		var ok bool
		var got string
		if err := pool.QueryRow(ctx, `SELECT capabilities = $2::jsonb, capabilities::text FROM `+table+` WHERE id = $1`, id, want).Scan(&ok, &got); err != nil {
			t.Fatalf("read %s %d: %v", table, id, err)
		}
		if !ok {
			t.Fatalf("%s %d capabilities = %s, want %s", table, id, got, want)
		}
	}
	checkAll := func() {
		t.Helper()
		jsonIs("machines", machineID, `{
			"contract": 1, "declared_at": "2026-12-02T12:00:00Z",
			"connector": {"version": "0.1.0", "fingerprint": "abc"},
			"present": {"odea/host.fs.browse": {"reliability": "observed", "via": "connector"}},
			"machine": {"missing": {"odea/host.fs.browse": "none"}},
			"inventory": {
				"tools": [{"tool": "claude-code", "state": "detecte", "installed": true}],
				"roots": [{"path": "/srv/work", "state": "detecte"}],
				"accounts": [{"provider": "anthropic", "label": "Max", "stable_identifier": true}]
			}
		}`)
		jsonIs("tool_accounts", accountID, `{
			"provider_label": "xAI", "main": "nom",
			"backoff": {"n": 2, "until": "2026-12-13T11:10:00Z"},
			"machines": {
				"nom": {"key": "k1", "tools": ["grok-build"], "state": "confirme", "seen_at": "2026-12-12T08:00:00Z", "error": "refused"},
				"etat": {"key": "new"}
			}
		}`)
		jsonIs("installations", installationID, `{
			"state": "absent",
			"models": ["bare", {"id": "m", "window": 200000, "default": true}],
			"repositories_detail": [{"path": "/srv/work/demo", "name": "demo", "needs_approval": true}],
			"gaps": [{"instruction": "i", "reading": "r", "when": "w"}],
			"stale": [{"kind": "skill", "path": "/s", "repository": "d", "lines": [1], "reasons": ["old"]}]
		}`)
		jsonIs("sessions", sessionID, `{
			"tool": "claude-code", "version": "1", "declared_at": "2026-12-02T12:00:00Z",
			"host": {"tool": "claude-code", "present": {"odea/session.wake.push": {}}, "missing": {"odea/session.terminate": "no"}}
		}`)
	}
	checkAll()

	// The migrated rows are read by the server.
	var raw []byte
	if err := pool.QueryRow(ctx, `SELECT capabilities FROM tool_accounts WHERE id = $1`, accountID).Scan(&raw); err != nil {
		t.Fatalf("read tool account: %v", err)
	}
	caps := domain.ReadCapabilities(raw)
	if m, ok := domain.ReadAccountMachine(caps.Machines["nom"]); !ok || m.Key != "k1" || caps.Backoff == nil || caps.Backoff.Until == "" {
		t.Fatalf("migrated account reads as %s", raw)
	}

	// A second run of the very same file is a no-op.
	body, err := fs.ReadFile(migrations.FS, "000080_capabilities_english_keys.sql")
	if err != nil {
		t.Fatalf("read 000080: %v", err)
	}
	if _, err := pool.Exec(ctx, string(body)); err != nil {
		t.Fatalf("re-run 000080: %v", err)
	}
	checkAll()
}
