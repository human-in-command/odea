package mcpconf

// The returned error never includes stdout or secret values, so it is safe to log.
type HelperFunc func(folder, helper string) (map[string]string, error)
