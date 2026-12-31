package grok

// Read-only: the adapter never creates or modifies `config.toml`; it refuses any launch or resume
// unless every required privacy/safety key is explicitly set to its safe value.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

type PrivacyRule struct {
	Section string
	Key     string
	Want    string
}

var RequiredPrivacyRules = []PrivacyRule{
	{Section: "features", Key: "telemetry", Want: "false"},
	{Section: "telemetry", Key: "trace_upload", Want: "false"},
	{Section: "cli", Key: "auto_update", Want: "false"},
	{Section: "harness", Key: "disable_workspace_teleport", Want: "true"},
	{Section: "diagnostics", Key: "error_reporting", Want: "false"},
}

func VerifyPrivacyConfig(tomlText string) []string {
	values := map[[2]string]string{}
	section := ""
	for _, raw := range strings.Split(tomlText, "\n") {
		line := strings.TrimSpace(stripTOMLComment(raw))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			hdr := strings.TrimSpace(line[1 : len(line)-1])
			if strings.HasPrefix(hdr, "[") && strings.HasSuffix(hdr, "]") {
				section = ""
				continue
			}
			section = strings.ToLower(hdr)
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.ToLower(strings.TrimSpace(k))
		v = strings.ToLower(unquoteTOML(strings.TrimSpace(v)))
		if strings.Contains(k, ".") {
			// Support dotted inline keys such as `features.telemetry = false`.
			if sec, leaf, hasDot := strings.Cut(k, "."); hasDot {
				if section != "" {
					sec = section + "." + sec
				}
				values[[2]string{strings.TrimSpace(sec), strings.TrimSpace(leaf)}] = v
				continue
			}
		}
		values[[2]string{section, k}] = v
	}

	var issues []string
	for _, rule := range RequiredPrivacyRules {
		got, present := values[[2]string{rule.Section, rule.Key}]
		switch {
		case !present:
			issues = append(issues, fmt.Sprintf("[%s] %s=%s (missing)", rule.Section, rule.Key, rule.Want))
		case got != rule.Want:
			issues = append(issues, fmt.Sprintf("[%s] %s=%s (lu : %s)", rule.Section, rule.Key, rule.Want, got))
		}
	}
	return issues
}

// Resolves the directory without writing it; "" when unknown.
func (a *Agent) grokHome() string {
	if gh := strings.TrimSpace(os.Getenv("GROK_HOME")); gh != "" {
		return machine.Expand(gh)
	}
	if a.Home == "" {
		return ""
	}
	return filepath.Join(a.Home, ".grok")
}

func (a *Agent) configPath() string {
	if a.Conf.Config != "" {
		return machine.Expand(a.Conf.Config)
	}
	if home := a.grokHome(); home != "" {
		return filepath.Join(home, "config.toml")
	}
	return ""
}

func (a *Agent) CheckPrivacyConfig() error {
	path := a.configPath()
	if path == "" {
		return contract.NewRefusal("grok config not found: unknown config.toml path")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return contract.NewRefusal("grok config missing or unreadable (%s): driver refuses to launch "+
			"without explicit disabling of telemetry, trace_upload, auto_update, workspace_teleport and error_reporting", path)
	}
	if issues := VerifyPrivacyConfig(string(b)); len(issues) > 0 {
		return contract.NewRefusal("grok config not hardened (%s): %s", path, strings.Join(issues, ", "))
	}
	return nil
}
