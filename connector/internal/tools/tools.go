// Package tools registers the machine's tool adapters (the Python
// `agora_contrat.OUTILS` registry): one package per tool, one line here.
package tools

import (
	"os"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/pyjson"
	"odea/connector/internal/tools/claude"
	"odea/connector/internal/tools/codex"
	"odea/connector/internal/tools/cursor"
	"odea/connector/internal/tools/dsh"
	"odea/connector/internal/tools/gemini"
	"odea/connector/internal/tools/grok"
	"odea/connector/internal/tools/opencode"
	"odea/connector/internal/tools/pi"
	"odea/connector/internal/tools/vibe"
	"odea/connector/internal/tools/zcode"
)

func toolConf(conf *config.MachineConfig, name string) *config.ToolConfig {
	tc := conf.ToolSection(name)
	if tc == nil || tc.Disabled {
		return nil
	}
	return tc
}

func legacyIDEConf(tc *config.ToolConfig) *pyjson.Object {
	if tc == nil || tc.Binary == "" {
		return nil
	}
	return pyjson.O("binaire", tc.Binary)
}

// All: the adapters, in the Python registration order (Claude Code, then
// ZCode), then Cursor (the IDE and its CLI), then Codex (the daemon adapter),
// then Gemini, OpenCode, Pi, DeepSeek Harness, Mistral Vibe and Grok Build
// (spawned by the connector).
// `conf`: the machine configuration (`tools` / `outils`); each tool receives
// its section if present and not disabled, otherwise nil. `journal`: injected
// (nil: silent), set by the connector.
func All(m contract.Machine, conf *config.MachineConfig, journal func(string)) []contract.Tool {
	return []contract.Tool{
		claude.New(m, toolConf(conf, claude.Tool), journal),
		claude.NewDesktop(m, toolConf(conf, claude.DesktopTool), os.Getenv("LOCALAPPDATA"), machine.PersonalFolder()),
		zcode.New(m, toolConf(conf, zcode.Tool), journal),
		cursor.NewIDE(m, legacyIDEConf(toolConf(conf, cursor.IDETool)), journal),
		cursor.NewAgent(m, toolConf(conf, cursor.AgentTool), journal),
		codex.New(m, toolConf(conf, codex.Tool), journal),
		gemini.New(m, toolConf(conf, gemini.Tool), journal),
		opencode.New(m, toolConf(conf, opencode.Tool), journal),
		pi.New(m, toolConf(conf, pi.Tool), journal),
		dsh.New(m, toolConf(conf, dsh.Tool), journal),
		vibe.New(m, toolConf(conf, vibe.Tool), journal),
		grok.New(m, toolConf(conf, grok.Tool), journal),
	}
}
