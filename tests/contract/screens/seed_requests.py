def seed(api):
    sender, _ = api.session("codex", "demo-vault-from", "demo-shop", "Builder")
    recipient, handle = api.session("codex", "demo-vault-to", "demo-docs", "Builder")
    session_id = int(recipient["X-Odea-Session"])
    api.sql("INSERT INTO teams (organization_id, name) SELECT id, 'Vault' FROM organizations ORDER BY id LIMIT 1")
    api.sql("INSERT INTO availabilities (agent_id, team_id, direction, granted_by, liaison_session_id) "
            "SELECT s.agent_id, t.id, 'both', (SELECT id FROM users ORDER BY id LIMIT 1), s.id "
            f"FROM sessions s, teams t WHERE s.id = {session_id} AND t.name = 'Vault'")
    return {"sender": sender, "recipient": recipient, "recipient_id": session_id, "handle": handle}
