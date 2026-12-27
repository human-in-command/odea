package local

// Protection reports whether a session is protected and its proof (#1641).
type Protection func(session int64) (proof string, protected bool)
