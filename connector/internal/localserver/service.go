package localserver

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"odea/connector/internal/machine"
)

const (
	LinuxSystemdUnitName = "odea-server.service"
	MacOSLaunchdLabel    = "org.odea.server"
	WindowsTaskName      = "OdeaServer"
)

var safeSystemdPathPattern = regexp.MustCompile(`^[A-Za-z0-9/._+@:~-]+$`)

type ServiceController interface {
	Install(binaryPath string, layout Layout) (string, error)
	Start() error
	Stop() error
	Remove(layout Layout) (string, error)
	Status(layout Layout) (ServiceStatus, string, string)
	Available() bool
}

func homeRelativeUnitPath(path, homeDir string) string {
	cleanHome := strings.TrimRight(homeDir, "/")
	if cleanHome != "" && strings.HasPrefix(path, cleanHome+"/") {
		return "%h/" + strings.TrimPrefix(path, cleanHome+"/")
	}
	return path
}

func RenderSystemdUnit(binaryPath, homeDir, rootDir string) (string, error) {
	for _, value := range []string{binaryPath, homeDir, rootDir} {
		if value != "" && !safeSystemdPathPattern.MatchString(value) {
			return "", fmt.Errorf("path requires escaping in systemd unit: %q", value)
		}
	}
	binRef := homeRelativeUnitPath(binaryPath, homeDir)
	execStart := binRef + " server run"
	if rootDir != "" && homeDir != "" && filepath.Clean(rootDir) != filepath.Clean(DefaultRootDir(homeDir)) {
		execStart += " --root " + homeRelativeUnitPath(rootDir, homeDir)
	}
	return strings.Join([]string{
		"[Unit]",
		"Description=Odea local server (odea-server and PostgreSQL 17)",
		"After=network-online.target",
		"",
		"[Service]",
		"Type=notify",
		"NotifyAccess=main",
		"ExecStart=" + execStart,
		"KillMode=mixed",
		"TimeoutStopSec=60",
		"Restart=on-failure",
		"RestartSec=5",
		"ManagedOOMPreference=avoid",
		"",
		"[Install]",
		"WantedBy=default.target",
		"",
	}, "\n"), nil
}

func RenderLaunchdPlist(binaryPath, homeDir string, layout Layout) string {
	args := []string{binaryPath, "server", "run"}
	if homeDir != "" && filepath.Clean(layout.Root) != filepath.Clean(DefaultRootDir(homeDir)) {
		args = append(args, "--root", layout.Root)
	}
	var argLines strings.Builder
	for _, arg := range args {
		argLines.WriteString("    <string>")
		argLines.WriteString(machine.XMLEscape(arg))
		argLines.WriteString("</string>\n")
	}
	return strings.Join([]string{
		`<?xml version="1.0" encoding="UTF-8"?>`,
		`<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">`,
		`<plist version="1.0">`,
		`<dict>`,
		`  <key>Label</key><string>` + MacOSLaunchdLabel + `</string>`,
		`  <key>ProgramArguments</key>`,
		`  <array>`,
		strings.TrimRight(argLines.String(), "\n"),
		`  </array>`,
		`  <key>RunAtLoad</key><true/>`,
		`  <key>KeepAlive</key><true/>`,
		`  <key>ThrottleInterval</key><integer>10</integer>`,
		`  <key>ExitTimeOut</key><integer>60</integer>`,
		`  <key>StandardOutPath</key><string>` + machine.XMLEscape(layout.SupervisorLogPath) + `</string>`,
		`  <key>StandardErrorPath</key><string>` + machine.XMLEscape(layout.SupervisorLogPath) + `</string>`,
		`</dict>`,
		`</plist>`,
		"",
	}, "\n")
}

func quoteWindowsArg(value string) string {
	trailing := len(value) - len(strings.TrimRight(value, `\`))
	return `"` + value + strings.Repeat(`\`, trailing) + `"`
}

func RenderWindowsTaskXML(binaryPath, sid, conhostPath, homeDir string, layout Layout) (string, error) {
	for _, value := range []string{binaryPath, sid, conhostPath, layout.Root} {
		if strings.ContainsAny(value, "\"\r\n\x00") {
			return "", fmt.Errorf("path cannot be written in a scheduled task: %q", value)
		}
	}
	extraArg := ""
	if homeDir != "" && filepath.Clean(layout.Root) != filepath.Clean(DefaultRootDir(homeDir)) {
		extraArg = " --root " + quoteWindowsArg(layout.Root)
	}
	command := binaryPath
	arguments := "server run" + extraArg
	if conhostPath != "" {
		command = conhostPath
		arguments = "--headless " + quoteWindowsArg(binaryPath) + " server run" + extraArg
	}
	userBlock := ""
	if sid != "" {
		userBlock = "\n      <UserId>" + machine.XMLEscape(sid) + "</UserId>"
	}
	workDirBlock := ""
	if layout.Root != "" {
		workDirBlock = "\n      <WorkingDirectory>" + machine.XMLEscape(layout.Root) + "</WorkingDirectory>"
	}
	return `<?xml version="1.0" encoding="UTF-16"?>
<Task version="1.3" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">
  <RegistrationInfo>
    <Description>Odea local server (odea-server and PostgreSQL 17), installed by odea server install.</Description>
  </RegistrationInfo>
  <Triggers>
    <LogonTrigger>
      <Enabled>true</Enabled>` + userBlock + `
    </LogonTrigger>
  </Triggers>
  <Principals>
    <Principal id="Author">` + userBlock + `
      <LogonType>InteractiveToken</LogonType>
      <RunLevel>LeastPrivilege</RunLevel>
    </Principal>
  </Principals>
  <Settings>
    <MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>
    <DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>
    <StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>
    <AllowHardTerminate>true</AllowHardTerminate>
    <StartWhenAvailable>true</StartWhenAvailable>
    <RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>
    <AllowStartOnDemand>true</AllowStartOnDemand>
    <Enabled>true</Enabled>
    <Hidden>false</Hidden>
    <RunOnlyIfIdle>false</RunOnlyIfIdle>
    <ExecutionTimeLimit>PT0S</ExecutionTimeLimit>
    <Priority>7</Priority>
    <RestartOnFailure>
      <Interval>PT1M</Interval>
      <Count>999</Count>
    </RestartOnFailure>
  </Settings>
  <Actions Context="Author">
    <Exec>
      <Command>` + machine.XMLEscape(command) + `</Command>
      <Arguments>` + machine.XMLEscape(arguments) + `</Arguments>` + workDirBlock + `
    </Exec>
  </Actions>
</Task>
`, nil
}
