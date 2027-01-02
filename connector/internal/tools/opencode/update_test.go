package opencode

import (
	"errors"
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/toolupdate"
)

func testUpdater(resolved string, answers map[string]string, ran *[]string) updater {
	return updater{
		home: "/home/u",
		host: toolupdate.Host{
			GOOS:     "linux",
			Resolve:  func(string) (string, error) { return resolved, nil },
			Writable: func(string) bool { return true },
			FindNPM:  func(string) string { return "npm" },
		},
		fetch: func(url string) ([]byte, error) {
			body, ok := answers[strings.TrimPrefix(url, toolupdate.NPMRegistry+"/")]
			if !ok {
				return nil, errors.New("unreachable")
			}
			return []byte(body), nil
		},
		run: func(name string, args ...string) error {
			*ran = append(*ran, name+" "+strings.Join(args, " "))
			return nil
		},
	}
}

const (
	npmInstalled  = "/home/u/opt/lib/node_modules/opencode-ai/bin/opencode.exe"
	curlInstalled = "/home/u/.opencode/bin/opencode"
	current       = "opencode-ai/latest"
	next          = "@opencode/cli/latest"
)

func TestRelease(t *testing.T) {
	cases := []struct {
		name            string
		answers         map[string]string
		version, newest string
	}{
		{"newer and another package", map[string]string{current: `{"version":"1.19.6"}`, next: `{"version":"2.7.0"}`}, "1.19.6", "2.7.0"},
		{"other package still on the same major", map[string]string{current: `{"version":"1.19.6"}`, next: `{"version":"1.0.0"}`}, "1.19.6", ""},
		{"current unreachable", map[string]string{next: `{"version":"2.7.0"}`}, "", ""},
		{"other package unreachable", map[string]string{current: `{"version":"1.19.6"}`}, "", ""},
		{"unreadable", map[string]string{current: `<html>`, next: `{"version":"2.7.0"}`}, "", ""},
		{"package moved to another major", map[string]string{current: `{"version":"2.0.0"}`, next: `{"version":"2.7.0"}`}, "", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			upd := testUpdater(npmInstalled, tc.answers, nil)
			got, err := upd.release(&contract.Installation{Binary: "opencode", Version: "1.19.5"})
			if got.Version != tc.version || (err == nil) != (tc.version != "") {
				t.Fatalf("version %q, %v", got.Version, err)
			}
			if tc.newest == "" {
				if got.NewerMajor != nil {
					t.Fatalf("no newer major expected: %+v", got.NewerMajor)
				}
			} else if got.NewerMajor == nil || got.NewerMajor.Version != tc.newest || got.NewerMajor.Package != nextMajorPackage {
				t.Fatalf("newer major %+v", got.NewerMajor)
			}
		})
	}
}

func TestUpdate(t *testing.T) {
	cases := []struct {
		name, resolved, installed, command string
	}{
		{"npm prefix, same major", npmInstalled, "1.19.5", "npm install -g --prefix /home/u/opt opencode-ai@1"},
		{"official installer", curlInstalled, "1.19.5", "opencode upgrade --method curl 1.19.6"},
		{"already latest", npmInstalled, "1.19.6", ""},
		{"ahead of latest", npmInstalled, "1.20.0", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var ran []string
			upd := testUpdater(tc.resolved, map[string]string{current: `{"version":"1.19.6"}`}, &ran)
			if _, err := upd.update(&contract.Installation{Binary: "opencode", Version: tc.installed}); err != nil {
				t.Fatal(err)
			}
			if strings.Join(ran, ";") != tc.command {
				t.Fatalf("ran %q, %q expected", ran, tc.command)
			}
		})
	}
}

func TestSecondMajorIsNotTouched(t *testing.T) {
	var ran []string
	upd := testUpdater(curlInstalled, nil, &ran)
	inst := &contract.Installation{Binary: "opencode", Version: "2.7.0"}
	wantReason := driverByMajor("2").UpdateUnavailableReason()
	if wantReason == "" || upd.readCondition(inst) != wantReason || upd.updateCondition(inst) != wantReason {
		t.Fatal("OpenCode 2 must be unavailable")
	}
	if _, err := upd.update(inst); err == nil || len(ran) != 0 {
		t.Fatalf("refusal expected, ran %q", ran)
	}
}
