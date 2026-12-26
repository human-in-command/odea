package mcpconf

// ACPHeader is a single header/env pair in the ACP 1.0 payload.
type ACPHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}
