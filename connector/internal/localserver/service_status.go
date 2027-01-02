package localserver

type ServiceStatus string

const (
	ServiceNotInstalled     ServiceStatus = "not_installed"
	ServiceInstalledStopped ServiceStatus = "installed_stopped"
	ServiceInstalledRunning ServiceStatus = "installed_running"
	ServiceUnavailable      ServiceStatus = "unavailable"
)
