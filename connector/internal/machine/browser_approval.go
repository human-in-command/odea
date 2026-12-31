package machine

func ContainingDeclaredRepository(path string, declared []string) string {
	if RepositoryKey(path) == "" {
		return ""
	}
	better, n := "", 0
	for _, d := range declared {
		dk := RepositoryKey(d)
		if dk == "" {
			continue
		}
		if _, ok := UnderRepositoryRoot(path, []string{d}); !ok {
			continue
		}
		if len(dk) > n {
			better, n = d, len(dk)
		}
	}
	return better
}

// The deepest declared repository containing the path decides; outside any, `approved` decides on the path itself.
// The browser's counterpart of the server's `depot_a_approuver`: both judge a folder the same way.
func BrowserApproved(path string, declared []string, approved func(string) bool) bool {
	if approved == nil {
		return false
	}
	if d := ContainingDeclaredRepository(path, declared); d != "" {
		return approved(d)
	}
	return approved(path)
}
