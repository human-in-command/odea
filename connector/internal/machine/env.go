package machine

import (
	"sort"
	"strings"
)

type EnvBuilder struct {
	order  []string
	values map[string]string
}

func NewEnvBuilder() *EnvBuilder { return &EnvBuilder{values: map[string]string{}} }

func (b *EnvBuilder) Set(k, v string) {
	if _, ok := b.values[k]; !ok {
		b.order = append(b.order, k)
	}
	b.values[k] = v
}

func (b *EnvBuilder) Filter(base, excludedList []string) {
	for _, kv := range base {
		k, v, _ := strings.Cut(kv, "=")
		discarded := false
		for _, p := range excludedList {
			if strings.HasPrefix(k, p) {
				discarded = true
				break
			}
		}
		if !discarded {
			b.Set(k, v)
		}
	}
}

func (b *EnvBuilder) Env() []string {
	out := make([]string, len(b.order))
	for i, k := range b.order {
		out[i] = k + "=" + b.values[k]
	}
	return out
}

// Order matters: the tool's own variables come last, so they win over the machine's configuration and the role.
func LaunchEnv(base, excludedList []string, extra map[string]string, role string, extras ...[2]string) []string {
	b := NewEnvBuilder()
	b.Filter(base, excludedList)
	keys := make([]string, 0, len(extra))
	for k := range extra {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		b.Set(k, extra[k])
	}
	if role != "" {
		b.Set("ODEA_ROLE", role)
	}
	for _, s := range extras {
		b.Set(s[0], s[1])
	}
	return b.Env()
}
