package operations

import "encoding/json"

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
