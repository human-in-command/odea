package connector

import (
	"encoding/json"

	"odea/connector/internal/pyjson"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

// servedConfig: a configuration, as the server serves it.
func servedConfig(cfg any) (typed apiv3.ConnectorConfigResponse) {
	raw, _ := json.Marshal(v3fake.Reply(nil, "GET /api/v3/connector/config", cfg))
	_ = json.Unmarshal(raw, &typed)
	return typed
}

// servedAction: an action, as the server serves it.
func servedAction(a *pyjson.Object) apiv3.Action {
	r := v3fake.Reply(nil, "GET /api/v3/connector/actions", pyjson.O("actions", []any{a}))
	first := pyjson.Obj(pyjson.List(pyjson.Obj(r).Get("actions"))[0])
	raw, _ := json.Marshal(first)
	var act apiv3.Action
	_ = json.Unmarshal(raw, &act)
	return act
}
