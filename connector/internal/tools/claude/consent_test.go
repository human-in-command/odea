package claude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/testhome"
	"odea/shared/apiv3"
)

// consentHome: a throwaway personal folder, configuration folder and
// administrator folder.
func consentHome(t *testing.T) (c *Claude, settings, managed string) {
	t.Helper()
	home := t.TempDir()
	testhome.Set(t, home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	managed = t.TempDir()
	return &Claude{managedDir: managed}, filepath.Join(home, ".claude", "settings.json"), managed
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func stateOf(consent *apiv3.LaunchConsent) apiv3.LaunchConsentState {
	if consent == nil {
		return ""
	}
	return consent.State
}

func TestLaunchConsent(t *testing.T) {
	const given, required, untold = apiv3.LaunchConsentGiven, apiv3.LaunchConsentRequired, apiv3.LaunchConsentState("")
	yes := `{"skipDangerousModePermissionPrompt":true}`
	for _, tc := range []struct {
		name string
		// Relative to: the user settings folder, the administrator folder, the
		// launch folder, the personal folder.
		user, managed, dropIn, local, shared, global string
		want                                         apiv3.LaunchConsentState
	}{
		{name: "no file", want: required},
		{name: "readable without the key", user: `{"model":"sonnet"}`, want: required},
		{name: "key in the user settings", user: yes, want: given},
		{name: "key set by the administrator", managed: yes, want: given},
		{name: "key in a drop-in", dropIn: yes, want: given},
		{name: "key in the folder's local settings", local: yes, want: given},
		{name: "shared project settings do not count", shared: yes, want: required},
		{name: "invalid user settings", user: `{"a":`, want: untold},
		{name: "not an object", user: `[]`, want: untold},
		{name: "another value", user: `{"skipDangerousModePermissionPrompt":false}`, want: untold},
		{name: "invalid administrator settings", managed: `{`, want: untold},
		{name: "former key alone", global: `{"bypassPermissionsModeAccepted":true}`, want: untold},
		{name: "invalid global file", global: `{`, want: untold},
		{name: "global file without the former key", global: `{"projects":{}}`, want: required},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, settings, managed := consentHome(t)
			folder := t.TempDir()
			home := filepath.Dir(filepath.Dir(settings))
			for path, content := range map[string]string{
				settings: tc.user,
				filepath.Join(managed, "managed-settings.json"):             tc.managed,
				filepath.Join(managed, "managed-settings.d", "10-org.json"): tc.dropIn,
				filepath.Join(folder, ".claude", "settings.local.json"):     tc.local,
				filepath.Join(folder, ".claude", "settings.json"):           tc.shared,
				filepath.Join(home, ".claude.json"):                         tc.global,
			} {
				if content != "" {
					writeFile(t, path, content)
				}
			}
			got := c.LaunchConsent(bypassMode, nil, folder)
			if stateOf(got) != tc.want {
				t.Fatalf("state %q, want %q", stateOf(got), tc.want)
			}
			if got != nil && got.Kind != apiv3.LaunchConsentUnpromptedActions {
				t.Errorf("kind %q", got.Kind)
			}
		})
	}
}

func TestLaunchConsentUnreadableSettings(t *testing.T) {
	c, settings, _ := consentHome(t)
	// A directory in place of the file: a read error that is not "missing".
	if err := os.MkdirAll(settings, 0o700); err != nil {
		t.Fatal(err)
	}
	if got := c.LaunchConsent(bypassMode, nil, ""); got != nil {
		t.Fatalf("unreadable settings declared %+v", got)
	}
}

func TestLaunchConsentFollowsModeAndLaunchEnvironment(t *testing.T) {
	c, settings, _ := consentHome(t)
	if got := c.LaunchConsent("acceptEdits", nil, ""); got != nil {
		t.Fatalf("another mode asks for %+v", got)
	}
	other := t.TempDir()
	writeFile(t, filepath.Join(other, "settings.json"), `{"skipDangerousModePermissionPrompt":true}`)
	env := map[string]string{"CLAUDE_CONFIG_DIR": other}
	if got := stateOf(c.LaunchConsent(bypassMode, env, "")); got != apiv3.LaunchConsentGiven {
		t.Errorf("launch configuration folder: %q", got)
	}
	if got := stateOf(c.LaunchConsent(bypassMode, nil, "")); got != apiv3.LaunchConsentRequired {
		t.Errorf("default configuration folder (%s): %q", settings, got)
	}
}

func TestGrantLaunchConsent(t *testing.T) {
	c, settings, _ := consentHome(t)
	writeFile(t, settings, "{\n  \"zeta\": 1.50,\n  \"alpha\": {\"b\": [true]}\n}\n")
	detail, err := c.GrantLaunchConsent(bypassMode, nil)
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	want := "{\n  \"zeta\": 1.50,\n  \"alpha\": {\n    \"b\": [\n      true\n    ]\n  },\n  \"skipDangerousModePermissionPrompt\": true\n}\n"
	if string(got) != want {
		t.Errorf("written:\n%s\nwant:\n%s", got, want)
	}
	if !strings.Contains(detail, "backup ") {
		t.Errorf("no backup said: %q", detail)
	}
	if s := stateOf(c.LaunchConsent(bypassMode, nil, "")); s != apiv3.LaunchConsentGiven {
		t.Errorf("after grant: %q", s)
	}
	// Twice: nothing more to write.
	if _, err := c.GrantLaunchConsent(bypassMode, nil); err != nil {
		t.Fatal(err)
	}
	if again, _ := os.ReadFile(settings); string(again) != want {
		t.Errorf("rewritten:\n%s", again)
	}
}

func TestGrantLaunchConsentCreatesMissingSettings(t *testing.T) {
	c, settings, _ := consentHome(t)
	if _, err := c.GrantLaunchConsent(bypassMode, nil); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(settings)
	if err != nil || string(got) != "{\n  \"skipDangerousModePermissionPrompt\": true\n}\n" {
		t.Fatalf("%q %v", got, err)
	}
}

func TestGrantLaunchConsentLeavesDoubtfulSettingsAlone(t *testing.T) {
	for _, content := range []string{`{"a":`, `[]`, "", `{"skipDangerousModePermissionPrompt":false}`} {
		c, settings, _ := consentHome(t)
		writeFile(t, settings, content)
		if _, err := c.GrantLaunchConsent(bypassMode, nil); err == nil {
			t.Errorf("%q: granted", content)
		}
		if got, _ := os.ReadFile(settings); string(got) != content {
			t.Errorf("%q rewritten as %q", content, got)
		}
	}
}

func TestGrantLaunchConsentWritesThroughALink(t *testing.T) {
	c, settings, _ := consentHome(t)
	real := filepath.Join(t.TempDir(), "dotfiles-settings.json")
	writeFile(t, real, `{}`)
	if err := os.MkdirAll(filepath.Dir(settings), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, settings); err != nil {
		t.Skip("symbolic links not available:", err)
	}
	if _, err := c.GrantLaunchConsent(bypassMode, nil); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Lstat(settings); err != nil || st.Mode()&os.ModeSymlink == 0 {
		t.Error("the link was replaced by a file")
	}
	if readConsentKey(real, consentKey) != keyTrue {
		t.Error("the linked file was not written")
	}
}
