package mcpconf

// HelperFunc executes a headersHelper command in folder and returns header
// key/value pairs. Its returned error must never include stdout/secret values.
type HelperFunc func(folder, helper string) (map[string]string, error)
