package operations

import "encoding/json"

type RawCall func(method, path string, body any) (json.RawMessage, error)

func answered[T any](ops *Operations, method, path string, body any) (T, json.RawMessage, error) {
	var zero T
	answer, err := ops.raw(method, path, body)
	if err != nil {
		return zero, nil, err
	}
	var received any
	if len(answer) > 0 {
		received = answer
	}
	out, kept, err := decodeMessagingReply[T](received)
	if err != nil {
		return zero, nil, err
	}
	written, _ := kept.(json.RawMessage)
	return out, written, nil
}
