def seed(api):
    sessions = [api.session("codex", f"demo-net-{index}", ("demo-shop", "demo-docs", "demo-mail")[index % 3],
                            "Builder") for index in range(9)]
    for first, second in ((0, 1), (1, 4), (3, 6), (5, 8)):
        api.call("POST", "/api/v3/threads", {
            "subject": f"Link {first}-{second}", "goal": "Link two towers",
            "participants": [sessions[second][1]]}, sessions[first][0])
    return {"sessions": sessions}
