package claude

// Detected only: its credentials are never read, and a Desktop login does not repair the CLI.
// Locations assumed, untested (no Windows or macOS machine when written); no official Linux application.
// The version is not read: starting the application would open a window.

import (
	"path/filepath"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

const DesktopTool = "claude-desktop"

type Desktop struct {
	conf       *config.ToolConfig
	candidates func() []string
}

func NewDesktop(m contract.Machine, conf *config.ToolConfig, localAppData, home string) *Desktop {
	if conf == nil {
		conf = &config.ToolConfig{}
	}
	b := &Desktop{conf: conf}
	b.candidates = func() []string { return desktopCandidates(m.Name(), localAppData, home) }
	return b
}

func (*Desktop) Name() string      { return DesktopTool }
func (*Desktop) ShortName() string { return DesktopTool }
func (*Desktop) Label() string     { return "Claude (application)" }

func desktopCandidates(goos, localAppData, home string) []string {
	var out []string
	switch goos {
	case "windows":
		if localAppData != "" {
			out = append(out, filepath.Join(localAppData, "AnthropicClaude", "claude.exe"),
				filepath.Join(localAppData, "Programs", "Claude", "Claude.exe"))
		}
	case "darwin":
		out = append(out, "/Applications/Claude.app/Contents/MacOS/Claude")
		if home != "" {
			out = append(out, filepath.Join(home, "Applications", "Claude.app", "Contents", "MacOS", "Claude"))
		}
	}
	return out
}

func (b *Desktop) DetectInstallation() (*contract.Installation, error) {
	cands := b.candidates()
	if b.conf.OrEmpty().Binary != "" {
		cands = []string{machine.Expand(b.conf.OrEmpty().Binary)}
	}
	for _, c := range cands {
		if c != "" && machine.IsRegularFile(c) {
			return &contract.Installation{Tool: DesktopTool, Binary: c}, nil
		}
	}
	return nil, nil
}

func (*Desktop) LocalSession(contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return nil, &contract.No{Reason: "the Claude Desktop app is not connected to Odea (the claude-code CLI is)"}
}

func (*Desktop) Version(*contract.LocalSession) string { return "" }

func (*Desktop) WhyNot() map[string]string {
	const r = "application detected only: the claude-code CLI handles spawns, and its identifiers are separate"
	return map[string]string{
		"odea/session.wake.push":     r,
		"odea/session.context.read":  r,
		"odea/session.model.read":    r,
		"odea/session.busy.read":     r,
		"odea/session.activity.read": r,
		"odea/session.tokens.read":   r,
		"odea/host.session.spawn":    r,
		"odea/session.terminate":     r,
		"odea/host.sessions.list":    r,
	}
}
