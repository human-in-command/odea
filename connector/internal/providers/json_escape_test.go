package providers

import "encoding/json"

func jsonEscape(s string) string {
	b, _ := json.Marshal(s)
	return string(b)[1 : len(b)-1]
}
