def seed(api):
    sessions = []
    for index in range(9):
        project = ("atlas", "borealis", "cassini")[index % 3]
        sessions.append(api.session("claude-code", f"essai-net-{index}", project, "Builder"))
    threads = []
    for first, second in ((0, 1), (1, 4), (3, 6), (5, 8)):
        other = api.call("GET", "/api/v3/sessions/me", None, sessions[second])["identity"]["handle"]
        thread = api.call("POST", "/api/v3/threads",
                          {"subject": f"Link {first}-{second}", "goal": "Link", "participants": [other]},
                          sessions[first])
        threads.append(thread["id"])
    return {"threads": threads}
