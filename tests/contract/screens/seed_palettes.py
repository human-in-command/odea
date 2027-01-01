REPOS = ("demo-alpha", "demo-beta", "demo-gamma", "demo-delta")
PLAN = (("captain-alpha", 0), ("watch-alpha", 0), ("captain-beta", 1), ("workshop-beta", 1), ("backup-beta", 1),
        ("workshop-gamma", 2), ("review-gamma", 2), ("watch-delta", 3), ("writer-delta", 3), ("backup-alpha", 0))


def seed(api):
    sessions = [api.session("codex", name, REPOS[repo], name.split("-")[0].title()) for name, repo in PLAN]

    def thread(subject, author, *others):
        api.call("POST", "/api/v3/threads", {
            "subject": subject, "goal": "Give the network something to draw",
            "participants": list(others)}, sessions[author][0])

    for first, second in ((0, 2), (7, 0), (5, 0), (5, 7), (3, 6), (1, 9), (4, 2), (8, 7)):
        thread(f"Link {first}-{second}", first, sessions[second][1])
    for index in (0, 2, 5):
        thread(f"Follow-up {index}", index, "admin@odea")
    for index, (headers, _) in enumerate(sessions):
        sid = int(headers["X-Odea-Session"])
        used = 20000 + 17000 * index
        api.sql(f"""
            INSERT INTO session_metrics (session_id, context_used, context_max, nature, metric_state, measured_at)
            VALUES ({sid}, {used}, 200000, 'fill', 'ok', now())
            ON CONFLICT (session_id) DO UPDATE
            SET context_used = {used}, context_max = 200000, nature = 'fill', metric_state = 'ok', measured_at = now();
        """)
    return {"sessions": len(sessions)}
