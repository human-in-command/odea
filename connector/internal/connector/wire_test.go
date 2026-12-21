package connector

import (
	"encoding/json"
	"strconv"

	"odea/connector/internal/pyjson"
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

// servedConfig: a configuration written in the old dialect, as the server
// serves it.
func servedConfig(cfg any) any { return v3fake.Fixture("GET /api/v3/connector/config", cfg) }

// servedAction: an action written in the old dialect, as the server serves it.
func servedAction(a *pyjson.Object) apiv3.Action {
	r := v3fake.Fixture("GET /api/v3/connector/actions", pyjson.O("actions", []any{a}))
	first := pyjson.Obj(pyjson.List(pyjson.Obj(r).Get("actions"))[0])
	raw, _ := json.Marshal(first)
	var act apiv3.Action
	_ = json.Unmarshal(raw, &act)
	if act.ID == 0 {
		if idNum, ok := pyjson.Int(first.Get("id")); ok {
			act.ID = idNum
		} else if idStr, ok := first.Get("id").(string); ok {
			act.ID, _ = strconv.ParseInt(idStr, 10, 64)
		}
	}
	return act
}
