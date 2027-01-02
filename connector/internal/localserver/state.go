package localserver

type ServerState string

const (
	StateNotInstalled ServerState = "not_installed"
	StateStopped      ServerState = "stopped"
	StateStarting     ServerState = "starting"
	StateRunning      ServerState = "running"
	StateDegraded     ServerState = "degraded"
)
