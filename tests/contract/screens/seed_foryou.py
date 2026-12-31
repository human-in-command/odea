HUMAN = "admin@odea"


def ask(api, headers, thread_id, text, **timing):
    request = {"recipients": [HUMAN], "question": True, "recommended": 1,
               "options": [{"label": "Deploy now"}, {"label": "Wait until Monday"}], **timing}
    return api.call("POST", f"/api/v3/threads/{thread_id}/messages", {"content": text, "request": request}, headers)


def seed(api):
    sessions = [api.session("claude-code", f"essai-{name}", "atlas", role)
                for name, role in (("alice", "Builder"), ("bruno", "Reviewer"), ("chloe", "Release"), ("dan", "Scout"))]
    threads = []
    for headers, subject in zip(sessions, ("Atlas rollout", "Atlas review", "Atlas release", "Atlas scouting")):
        thread = api.call("POST", "/api/v3/threads",
                          {"subject": subject, "goal": subject, "participants": [HUMAN]}, headers)
        threads.append(thread["id"])
    questions = {"normal": "Which changelog tone should we keep?",
                 "background": "Should the old fixtures be archived someday?",
                 "blocking": "The migration is stuck: which branch do we keep?"}
    ask(api, sessions[0], threads[0], questions["normal"])
    ask(api, sessions[1], threads[1], questions["background"], urgency="background")
    ask(api, sessions[2], threads[2], questions["blocking"], urgency="blocking")
    return {"questions": questions, "threads": threads, "sessions": sessions}
