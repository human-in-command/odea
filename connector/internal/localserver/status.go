package localserver

import (
	"fmt"
	"strings"
)

type StatusReport struct {
	State         ServerState   `json:"state"`
	RootDir       string        `json:"root_dir"`
	ListenAddr    string        `json:"listen_addr,omitempty"`
	Healthy       bool          `json:"healthy"`
	OdeaVersion   string        `json:"odea_version,omitempty"`
	PGVersion     string        `json:"pg_version,omitempty"`
	ServerPID     int           `json:"server_pid,omitempty"`
	PostgresPID   int           `json:"postgres_pid,omitempty"`
	SupervisorPID int           `json:"supervisor_pid,omitempty"`
	ServiceStatus ServiceStatus `json:"service_status"`
	ServiceDetail string        `json:"service_detail,omitempty"`
	LingerState   string        `json:"linger_state,omitempty"`
	DataPresent   bool          `json:"data_present"`
	Detail        string        `json:"detail,omitempty"`
}

func FormatStatusReport(report StatusReport) string {
	var out strings.Builder
	fmt.Fprintf(&out, "state: %s\n", report.State)
	fmt.Fprintf(&out, "folder: %s\n", report.RootDir)
	if report.ListenAddr != "" {
		fmt.Fprintf(&out, "listen: http://%s\n", report.ListenAddr)
	}
	if report.OdeaVersion != "" {
		fmt.Fprintf(&out, "odea-server: %s\n", report.OdeaVersion)
	}
	if report.PGVersion != "" {
		fmt.Fprintf(&out, "postgresql: %s\n", report.PGVersion)
	}
	if report.SupervisorPID > 0 {
		fmt.Fprintf(&out, "supervisor pid: %d\n", report.SupervisorPID)
	}
	if report.ServerPID > 0 {
		fmt.Fprintf(&out, "server pid: %d\n", report.ServerPID)
	}
	if report.PostgresPID > 0 {
		fmt.Fprintf(&out, "postgres pid: %d\n", report.PostgresPID)
	}
	fmt.Fprintf(&out, "healthy: %t\n", report.Healthy)
	if report.ServiceDetail != "" {
		fmt.Fprintf(&out, "service: %s (%s)\n", report.ServiceStatus, report.ServiceDetail)
	} else {
		fmt.Fprintf(&out, "service: %s\n", report.ServiceStatus)
	}
	if report.LingerState != "" {
		fmt.Fprintf(&out, "linux linger: %s\n", report.LingerState)
	}
	if report.DataPresent && report.State == StateNotInstalled {
		out.WriteString("data: preserved on disk (pass --purge to odea server uninstall to delete)\n")
	}
	if report.Detail != "" {
		fmt.Fprintf(&out, "detail: %s\n", report.Detail)
	}
	return out.String()
}
