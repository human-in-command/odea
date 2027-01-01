//go:build windows

package machine

// Past sessions are not used on Windows (Rules.Sessions is false): the pure logic runs on the real disk and in git.

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"

	"odea/connector/internal/config"
	"odea/connector/internal/contract"
)

// Validating a repository takes about 28 ms on a measured Windows machine.
const gitTimeout = 10 * time.Second

func DiscoveryConf(conf *config.MachineConfig) *contract.Rules {
	return WindowsDiscoveryConf(conf, WindowsEnv{Profile: PersonalFolder(), Drive: os.Getenv("SystemDrive"),
		Exists: IsDir, Cloud: onCloudVolume, Env: os.Getenv})
}

func onCloudVolume(path string) bool {
	root, err := windows.UTF16PtrFromString(filepath.VolumeName(path) + `\`)
	if err != nil {
		return false
	}
	name := make([]uint16, windows.MAX_PATH+1)
	if windows.GetVolumeInformation(root, &name[0], uint32(len(name)), nil, nil, nil, nil, 0) != nil {
		return false
	}
	return CloudVolume(windows.UTF16ToString(name))
}

func UnderRoot(path string, roots []string) (string, bool) {
	return UnderWindowsRoot(path, roots)
}

func AllowedPath(path string, r *contract.Rules) (string, bool) {
	return WindowsAllowedPath(path, r, PersonalFolder(), WindowsDisk{Read: readWindowsDir}, IsDir)
}

func ExcludedUnder(base, real string, r *contract.Rules) bool {
	if r == nil {
		r = &contract.Rules{}
	}
	profile := PersonalFolder()
	current := WindowsPath(base)
	real = WindowsPath(real)
	sep := func(r rune) bool { return r == '\\' }
	doneSet := len(strings.FieldsFunc(current, sep))
	parts := strings.FieldsFunc(real, sep)
	if len(parts) < doneSet {
		return true
	}
	for _, part := range parts[doneSet:] {
		current = joinWindows(current, part)
		if IsExcludedWindows(current, r, r.Hidden, profile) {
			return true
		}
	}
	return false
}

func FindRepositories(r *contract.Rules, journal func(string)) []string {
	var out []string
	for _, d := range FindWindowsRepositories(r, PersonalFolder(), localDisk(journal), journal) {
		out = append(out, d.Path)
	}
	return out
}

func Discover(r *contract.Rules, sessionFolders []string, explicitList []Pair, confirmedChoices []string, journal func(string)) []Row {
	resolve := func(p string) (string, bool) {
		real := RealPath(Expand(p))
		if c := WindowsPath(real); c != "" {
			real = c
		}
		return real, IsDir(real)
	}
	return DiscoverWindows(r, PersonalFolder(), localDisk(journal), explicitList, confirmedChoices, resolve, journal)
}

// Without git in the PATH, each folder with `.git` counts, unvalidated and unattached; the journal says so.
func localDisk(journal func(string)) WindowsDisk {
	d := WindowsDisk{Read: readWindowsDir}
	if git, err := exec.LookPath("git"); err == nil {
		d.Git = func(folder string) (string, string, error) { return windowsRevParse(git, folder) }
	} else if journal != nil {
		journal("discovery: git not found in PATH, repositories not validated by git")
	}
	return d
}

func readWindowsDir(folder string) ([]WindowsEntry, error) {
	readList, err := os.ReadDir(folder)
	if err != nil {
		return nil, err
	}
	out := make([]WindowsEntry, 0, len(readList))
	for _, e := range readList {
		x := WindowsEntry{Name: e.Name(), Folder: e.IsDir(), Reparse: e.Type()&os.ModeSymlink != 0}
		if info, err := e.Info(); err == nil {
			windowsAttributes(&x, info)
		}
		out = append(out, x)
	}
	return out, nil
}

// Lstat, not Stat: a junction or symlink must not be followed (Windows reparse points).
func windowsStat(path string) (WindowsEntry, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return WindowsEntry{}, err
	}
	x := WindowsEntry{Name: info.Name(), Folder: info.IsDir(), Reparse: info.Mode()&os.ModeSymlink != 0}
	windowsAttributes(&x, info)
	return x, nil
}

// Go's mode does not always flag junctions: FILE_ATTRIBUTE_REPARSE_POINT also covers them, when the attributes are readable.
func windowsAttributes(x *WindowsEntry, info os.FileInfo) {
	if a, ok := info.Sys().(*syscall.Win32FileAttributeData); ok {
		x.Folder = a.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0
		x.Reparse = a.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
	}
}

// The folder is passed as one argument (paths with spaces), without a console window.
func windowsRevParse(git, folder string) (string, string, error) {
	cmd, end := CommandWithTimeout(gitTimeout, git, WindowsGitArguments(folder)...)
	defer end()
	cmd.Stdin = nil
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
	output, err := cmd.Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) && len(ee.Stderr) > 0 {
			return "", "", errors.New(strings.TrimSpace(string(ee.Stderr)))
		}
		return "", "", err
	}
	lines := strings.Split(strings.ReplaceAll(strings.TrimSpace(string(output)), "\r\n", "\n"), "\n")
	if len(lines) < 2 {
		return "", "", errors.New("unreadable output: " + strings.TrimSpace(string(output)))
	}
	return strings.TrimSpace(lines[0]), strings.TrimSpace(lines[1]), nil
}
