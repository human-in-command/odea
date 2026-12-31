"""A session that asks the questions answered in the gesture scenario: one thread
and one card for each screen variant."""

VARIANTS = [f"{size}-{theme}-{lang}" for size in ("desktop", "phone") for theme in ("dark", "light")
            for lang in ("fr", "en")]


def seed(api):
    headers, _ = api.session("codex", "demo-asker", "demo-shop", "Planner")
    out = {}
    for variant in VARIANTS:
        thread = api.call("POST", "/api/v3/threads", {
            "subject": f"Delivery options ({variant})", "goal": "Pick the delivery date shown to customers",
            "participants": ["admin@odea"],
        }, headers)["id"]
        question = f"Which delivery date should the checkout show? ({variant})"
        api.call("POST", f"/api/v3/threads/{thread}/requests", {
            "content": question, "to": ["admin@odea"], "recommended": 1,
            "options": [{"label": "The earliest possible day"}, {"label": "The guaranteed day"}],
        }, headers)
        out[variant] = {"thread": thread, "question": question}
    return out
