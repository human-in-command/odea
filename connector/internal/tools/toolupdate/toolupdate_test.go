package toolupdate

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"odea/connector/internal/contract"
)

func fakeHost(resolved, npm string, readOnly ...string) Host {
	return Host{
		GOOS:    "linux",
		Resolve: func(string) (string, error) { return resolved, nil },
		Writable: func(dir string) bool {
			slash := filepath.ToSlash(dir)
			for _, r := range readOnly {
				if slash == filepath.ToSlash(r) {
					return false
				}
			}
			return true
		},
		FindNPM: func(string) string { return npm },
	}
}

func TestLocate(t *testing.T) {
	layout := Layout{Package: "tool", Installer: func(p string) bool { return strings.HasPrefix(p, "/home/u/.tool/") }}
	inst := &contract.Installation{Binary: "/home/u/.local/bin/tool"}
	cases := []struct {
		name, resolved, npm string
		readOnly            []string
		method              Method
		update              string
	}{
		{"npm prefix", "/home/u/opt/lib/node_modules/tool/bin/tool", "/usr/bin/npm", nil, MethodNPM, ""},
		{"npm absent", "/home/u/opt/lib/node_modules/tool/bin/tool", "", nil, MethodNPM, "npm not found"},
		{"npm owned by root", "/usr/lib/node_modules/tool/bin/tool", "/usr/bin/npm", []string{"/usr/lib/node_modules"}, MethodNPM, "not writable"},
		{"official installer", "/home/u/.tool/bin/tool", "", nil, MethodInstaller, ""},
		{"installer read-only", "/home/u/.tool/bin/tool", "", []string{"/home/u/.local/bin"}, MethodInstaller, "not writable"},
		{"system package", "/usr/lib/tool/tool", "", nil, MethodSystem, SystemManaged},
		{"homebrew formula", "/opt/homebrew/Cellar/tool/1/libexec/lib/node_modules/tool/bin/tool", "", nil, MethodSystem, SystemManaged},
		{"unknown", "/home/u/bin/wrapper", "", nil, MethodUnknown, UnknownInstall},
		{"other package", "/home/u/opt/lib/node_modules/other/bin/tool", "", nil, MethodUnknown, UnknownInstall},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			host := fakeHost(tc.resolved, tc.npm, tc.readOnly...)
			found := host.Locate(inst, layout)
			if found.Method != tc.method {
				t.Fatalf("method %d, %d expected", found.Method, tc.method)
			}
			got := host.UpdateCondition(found)
			if (tc.update == "") != (got == "") || !strings.Contains(got, tc.update) {
				t.Fatalf("condition %q, %q expected", got, tc.update)
			}
		})
	}
}

func TestLocateNothing(t *testing.T) {
	broken := fakeHost("", "")
	broken.Resolve = func(string) (string, error) { return "", errors.New("gone") }
	windows := fakeHost("/home/u/opt/lib/node_modules/tool/bin/tool", "npm")
	windows.GOOS = "windows"
	inst := &contract.Installation{Binary: "tool"}
	for _, found := range []Install{broken.Locate(inst, Layout{Package: "tool"}), windows.Locate(inst, Layout{Package: "tool"}), windows.Locate(nil, Layout{})} {
		if found.Method != MethodUnknown {
			t.Fatalf("unknown expected, got %+v", found)
		}
	}
}

func TestNPMVersion(t *testing.T) {
	cases := []struct {
		name, body string
		err        error
		want       string
	}{
		{"version", `{"version":"2.1.0"}`, nil, "2.1.0"},
		{"unreachable", "", errors.New("refused"), ""},
		{"unreadable", "<html>", nil, ""},
		{"no version", `{}`, nil, ""},
		{"not a version", `{"version":"soon"}`, nil, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := NPMVersion(func(string) ([]byte, error) { return []byte(tc.body), tc.err }, "tool", "latest")
			if got != tc.want || (err == nil) != (tc.want != "") {
				t.Fatalf("got %q, %v", got, err)
			}
		})
	}
}

func TestNewer(t *testing.T) {
	cases := []struct {
		candidate, current string
		want               bool
	}{
		{"1.2.0", "1.1.9", true},
		{"1.10.0", "1.9.0", true},
		{"1.2.0", "1.2.0", false},
		{"1.1.0", "1.2.0", false},
		{"soon", "1.2.0", false},
		{"1.2.0", "", false},
	}
	for _, tc := range cases {
		if got := Newer(tc.candidate, tc.current); got != tc.want {
			t.Errorf("Newer(%q, %q) = %v", tc.candidate, tc.current, got)
		}
	}
}
