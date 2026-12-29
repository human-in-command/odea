package operations

import (
	"encoding/json"

	"odea/connector/internal/pyjson"
)

// rawOf serves a fake Call as the route's bytes.
func rawOf(call Call) RawCall {
	return func(method, path string, body any) (json.RawMessage, error) {
		reply, err := call(method, path, body)
		if err != nil || reply == nil {
			return nil, err
		}
		return json.Marshal(reply)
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
