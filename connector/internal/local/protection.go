package local

const CodeSessionSecretsUnreadable = "session_secrets_unreadable"

type Protection func(session int64) ProtectionState
