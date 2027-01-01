package machine

import (
	"odea/connector/internal/contract"
	"odea/connector/internal/pyjson"
)

// Field order (os, noyau, arch, wsl, version) matches the Python connector's output; empty fields are omitted.
func SystemView(s contract.System) *pyjson.Object {
	o := pyjson.New()
	for _, kv := range [][2]string{{"os", s.OS}, {"kernel", s.Kernel}, {"arch", s.Arch}} {
		if kv[1] != "" {
			o.Set(kv[0], kv[1])
		}
	}
	if s.WSL != nil {
		o.Set("wsl", *s.WSL)
	}
	if s.Version != "" {
		o.Set("version", s.Version)
	}
	return o
}
