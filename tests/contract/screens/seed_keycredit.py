"""API keys with invented spending: one stated, one blank, one half stated, one unpriced."""

import datetime

LABELS = {"filled": "Demo key filled", "blank": "Demo key blank", "half": "Demo key half",
          "unknown": "Demo key unpriced", "typed": "Demo key typed"}


def seed(api):
    token = {"X-Odea-Token": api.base["token"]}
    api.call("PUT", "/api/v3/connector/tool-accounts", {"tool_accounts": [
        {"provider": "anthropic", "label": label, "type": "api", "identifier": f"anthropic:api:demo-{case}",
         "state": "confirmed", "tools": ["claude-code"], "reliability": "official", "quotas": []}
        for case, label in LABELS.items()]}, token)
    panel = api.call("GET", "/api/v3/ui/quotas", None, api.owner)
    ids = {case: next(a["id"] for a in panel["tool_accounts"] if a["label"] == label)
           for case, label in LABELS.items()}
    renews = (datetime.date.today() + datetime.timedelta(days=18)).isoformat()
    for case, account in ids.items():
        api.call("POST", f"/api/v3/ui/tool-accounts/{account}/key-terms",
                 {"unused_credit": "lost", "at_zero": "stops"}, api.owner)
    for case, terms in (("filled", {"credit_per_month_usd": 100, "credit_renews_on": renews}),
                        ("half", {"credit_per_month_usd": 100}),
                        ("unknown", {"credit_per_month_usd": 100, "credit_renews_on": renews})):
        api.call("POST", f"/api/v3/ui/tool-accounts/{ids[case]}/key-terms",
                 {"unused_credit": "lost", "at_zero": "stops", **terms}, api.owner)
    for case, model in (("filled", "claude-sonnet-5-5"), ("unknown", "demo-unpriced-model")):
        headers, _ = api.session("claude-code", f"demo-{case}", "demo-shop", "Developer")
        session = int(headers["X-Odea-Session"])
        api.sql(f"UPDATE sessions SET tool_account_id = {ids[case]}, model = '{model}' WHERE id = {session}")
        api.sql("INSERT INTO activity_minutes (session_id, minute, working_seconds, input_tokens, "
                "output_tokens, cache_read_tokens, cache_write_tokens, requests) VALUES "
                f"({session}, date_trunc('minute', now()) - interval '3 minutes', 30, 1000000, 2000000, 0, 0, 20)")
    return {"ids": ids, "labels": LABELS, "renews": renews}
