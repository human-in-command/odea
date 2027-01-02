package localserver

import (
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"odea/connector/internal/machine"
)

type processIdentity struct {
	program       string
	binary        string
	args          []string
	folderOption  string
	folder        string
	defaultFolder string
	goos          string
}

func serverIdentity(layout Layout) processIdentity {
	return processIdentity{binary: layout.ServerBinary, goos: layout.GOOS}
}

func postgresIdentity(layout Layout) processIdentity {
	return processIdentity{program: "postgres", folderOption: "-D", folder: layout.PGDataDir, goos: layout.GOOS}
}

func supervisorIdentity(layout Layout) processIdentity {
	return processIdentity{
		args:          []string{"server", "run"},
		folderOption:  "--root",
		folder:        layout.Root,
		defaultFolder: DefaultRootDir(machine.PersonalFolder()),
		goos:          layout.GOOS,
	}
}

func (i processIdentity) matches(argv []string) bool {
	if len(argv) == 0 {
		return false
	}
	if i.program != "" {
		base := argv[0][strings.LastIndexAny(argv[0], `/\`)+1:]
		if strings.TrimSuffix(strings.ToLower(base), ".exe") != i.program {
			return false
		}
	}
	if i.binary != "" && !samePath(argv[0], i.binary, i.goos) {
		return false
	}
	if len(argv) <= len(i.args) || !slices.Equal(argv[1:1+len(i.args)], i.args) {
		return false
	}
	if i.folderOption == "" {
		return true
	}
	given := optionValue(argv[1+len(i.args):], i.folderOption)
	if given == "" {
		given = i.defaultFolder
	}
	return given != "" && samePath(given, i.folder, i.goos)
}

func optionValue(args []string, option string) string {
	value := ""
	for idx, arg := range args {
		attached, found := strings.CutPrefix(arg, option)
		switch {
		case !found:
		case attached != "":
			value = strings.TrimPrefix(attached, "=")
		case idx+1 < len(args):
			value = args[idx+1]
		}
	}
	return value
}

func pathKey(given, goos string) string {
	given = filepath.ToSlash(given)
	if goos == "windows" {
		given = strings.ToLower(strings.ReplaceAll(given, `\`, "/"))
	}
	return path.Clean(given)
}

func samePath(given, own, goos string) bool {
	if pathKey(given, goos) == pathKey(own, goos) {
		return true
	}
	if !filepath.IsAbs(given) {
		return false
	}
	givenInfo, givenErr := os.Stat(given)
	ownInfo, ownErr := os.Stat(own)
	return givenErr == nil && ownErr == nil && os.SameFile(givenInfo, ownInfo)
}
