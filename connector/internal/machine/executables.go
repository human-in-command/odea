package machine

// A service runs with a reduced PATH (frozen at logon on Windows): what a terminal finds, the service may not.
// A lookup therefore goes on to the locations where the tools install themselves.

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

func FindExecutable(name string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	return KnownExecutable(PersonalFolder(), name, runtime.GOOS)
}

func KnownExecutable(home, name, goos string) string {
	for _, p := range knownPaths(home, name, goos) {
		if IsExecutable(p, goos) {
			return p
		}
	}
	return ""
}

// On Windows os.Stat sets no execution bit: a regular file is enough there.
func ExecutableMode(mode os.FileMode, goos string) bool {
	return mode.IsRegular() && (goos == "windows" || mode&0o111 != 0)
}

func IsExecutable(p, goos string) bool {
	st, err := os.Stat(p)
	return err == nil && ExecutableMode(st.Mode(), goos)
}

// Tried in order of preference (nvm: the most recent node version first).
func knownPaths(home, name, goos string) []string {
	if goos == "windows" {
		return knownPathsWindows(home, name)
	}
	out := []string{
		filepath.Join(home, ".local", "bin", name),
		filepath.Join(home, ".claude", "local", name),
	}
	nvm, _ := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin", name))
	sort.SliceStable(nvm, func(i, j int) bool {
		vi := nodeVersion(filepath.Base(filepath.Dir(filepath.Dir(nvm[i]))))
		vj := nodeVersion(filepath.Base(filepath.Dir(filepath.Dir(nvm[j]))))
		return newer(vi, vj)
	})
	out = append(out, nvm...)
	for _, d := range []string{".npm-global/bin", ".bun/bin", ".volta/bin", ".yarn/bin"} {
		out = append(out, filepath.Join(home, d, name))
	}
	return append(out, "/usr/local/bin/"+name, "/opt/homebrew/bin/"+name)
}

// In each folder the program is tried before its batch launcher; npm leaves only the launcher.
func knownPathsWindows(home, name string) []string {
	var out []string
	for _, d := range []string{".local/bin", "AppData/Roaming/npm", ".bun/bin", "AppData/Local/Volta/bin",
		"AppData/Local/Microsoft/WinGet/Links", "scoop/shims"} {
		for _, ext := range []string{".exe", ".cmd"} {
			out = append(out, filepath.Join(home, filepath.FromSlash(d), name+ext))
		}
	}
	return out
}

func nodeVersion(name string) []int {
	var out []int
	for _, x := range strings.Split(strings.TrimPrefix(name, "v"), ".") {
		n, err := strconv.Atoi(x)
		if err != nil {
			return nil
		}
		out = append(out, n)
	}
	return out
}

func newer(a, b []int) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return len(a) > len(b)
}
