package operations

import (
	"encoding/json"

	"odea/connector/internal/pyjson"
)

// rawOf serves a fake Call as the route's bytes.
func rawOf(call func(method, path string, body any) (any, error)) RawCall {
	return func(method, path string, body any) (json.RawMessage, error) {
		reply, err := call(method, path, body)
		if err != nil || reply == nil {
			return nil, err
		}
		return json.Marshal(reply)
	}
}

func rawAPI(call func(method, path string, body any, session int64) (any, error)) func(alias, method, path string, body any, session int64) (json.RawMessage, error) {
	return func(_, method, path string, body any, session int64) (json.RawMessage, error) {
		return rawOf(func(method, path string, body any) (any, error) { return call(method, path, body, session) })(method, path, body)
	}
}

func asBody(sent any) *pyjson.Object {
	data, err := json.Marshal(sent)
	if err != nil {
		return nil
	}
	loaded, err := pyjson.Load(data)
	if err != nil {
		return nil
	}
	return pyjson.Obj(loaded)
}
