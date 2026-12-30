package operations

import (
	"bytes"
	"encoding/json"
)

func rawBytesOf(raw any) []byte {
	switch value := raw.(type) {
	case nil:
		return nil
	case json.RawMessage:
		return bytes.TrimSpace(value)
	case []byte:
		return bytes.TrimSpace(value)
	}
	data, err := json.Marshal(raw)
	if err != nil {
		return nil
	}
	return bytes.TrimSpace(data)
}
