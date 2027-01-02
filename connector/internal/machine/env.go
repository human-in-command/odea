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

var serverSecretEnvKeys = []string{
	"ODEA_DATABASE_URL",
	"ODEA_SECRET_KEY",
	"ODEA_SECRET_FORMER_KEYS",
	"ODEA_S3_SECRET_KEY",
	"ODEA_S3_ACCESS_KEY",
	"PGPASSWORD",
}

func isServerSecretEnvKey(name string) bool {
	for _, secretKey := range serverSecretEnvKeys {
		if strings.EqualFold(name, secretKey) {
			return true
		}
	}
	return false
}

func StripServerSecrets(base []string) []string {
	cleaned := make([]string, 0, len(base))
	for _, entry := range base {
		key, _, _ := strings.Cut(entry, "=")
		if isServerSecretEnvKey(key) {
			continue
		}
		cleaned = append(cleaned, entry)
	}
	return cleaned
}

// Order matters: the tool's own variables come last, so they win over the machine's configuration and the role.
func LaunchEnv(base, excludedList []string, extra map[string]string, role string, extras ...[2]string) []string {
	builder := NewEnvBuilder()
	builder.Filter(StripServerSecrets(base), excludedList)
	keys := make([]string, 0, len(extra))
	for key := range extra {
		if isServerSecretEnvKey(key) {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		builder.Set(key, extra[key])
	}
	if role != "" {
		builder.Set("ODEA_ROLE", role)
	}
	for _, pair := range extras {
		if isServerSecretEnvKey(pair[0]) {
			continue
		}
		builder.Set(pair[0], pair[1])
	}
	return builder.Env()
}
