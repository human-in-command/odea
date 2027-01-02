package opencode

import (
	"cmp"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
	"odea/connector/internal/tools/opencode/driver"
	"odea/connector/internal/tools/turnspine"
	"odea/shared/toolcompat"
)

var _ contract.DetectsMajors = (*Agent)(nil)

func sideBySideCandidates(goos, home string) []string {
	names := []string{"opencode2", "opencode-2"}
	var out []string
	for _, name := range names {
		exe := name
		if goos == "windows" {
			exe += ".exe"
		}
		if home != "" {
			if goos == "windows" {
				out = append(out, filepath.Join(home, ".opencode", "bin", exe))
			} else {
				out = append(out,
					filepath.Join(home, ".local", "bin", exe),
					filepath.Join(home, ".opencode", "bin", exe),
				)
			}
		}
		if p := machine.FindExecutable(name); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (a *Agent) allMajorCandidates() []string {
	if a.majorCandidates != nil {
		return a.majorCandidates()
	}
	var raw []string
	if primary := a.binary(""); primary != "" {
		raw = append(raw, primary)
	}
	if a.Candidates != nil {
		raw = append(raw, a.Candidates()...)
	}
	raw = append(raw, sideBySideCandidates(a.Goos, a.Home)...)
	return raw
}

func (a *Agent) readBinaryVersion(bin string) string {
	probe := a.probeVersion
	if probe == nil {
		probe = a.readVersion
	}
	if probe == nil {
		probe = versionOf
	}
	a.vmu.Lock()
	defer a.vmu.Unlock()
	if a.majorVersions == nil {
		a.majorVersions = map[string]*machine.VersionCache{}
	}
	cache := a.majorVersions[bin]
	if cache == nil {
		cache = &machine.VersionCache{}
		a.majorVersions[bin] = cache
	}
	return cache.Read(bin, func() string { return probe(bin) })
}

func (a *Agent) majorOfBinary(bin string) string {
	if bin == "" {
		return ""
	}
	v := a.readBinaryVersion(bin)
	if v == "" {
		return ""
	}
	return toolcompat.Major(Tool, contract.NormalizeVersionForCompat(v))
}

func (a *Agent) DetectMajors() ([]contract.InstalledMajor, error) {
	seenPaths := map[string]bool{}
	seenMajors := map[string]bool{}
	var out []contract.InstalledMajor
	for _, cand := range a.allMajorCandidates() {
		bin := turnspine.FirstFile([]string{machine.Expand(cand)})
		if bin == "" {
			continue
		}
		real := machine.RealPath(bin)
		if seenPaths[real] {
			continue
		}
		seenPaths[real] = true
		ver := a.readBinaryVersion(bin)
		if ver == "" {
			continue
		}
		major := toolcompat.Major(Tool, contract.NormalizeVersionForCompat(ver))
		if major == "" || seenMajors[major] {
			continue
		}
		seenMajors[major] = true
		out = append(out, contract.InstalledMajor{
			Major:         major,
			Version:       ver,
			Binary:        bin,
			SourceVersion: filepath.Base(bin) + " --version",
		})
	}
	slices.SortFunc(out, func(x, y contract.InstalledMajor) int {
		numX, errX := strconv.Atoi(x.Major)
		numY, errY := strconv.Atoi(y.Major)
		if errX == nil && errY == nil {
			if c := cmp.Compare(numX, numY); c != 0 {
				return c
			}
		}
		return cmp.Compare(x.Major, y.Major)
	})
	return out, nil
}

func (a *Agent) resolveMajorBinary(major string) string {
	want := strings.TrimSpace(major)
	if want == "" {
		return a.binary("")
	}
	majors, err := a.DetectMajors()
	if err != nil {
		return ""
	}
	for _, m := range majors {
		if m.Major == want {
			return m.Binary
		}
	}
	return ""
}

func (a *Agent) coexistingMajors() bool {
	majors, err := a.DetectMajors()
	return err == nil && len(majors) >= 2
}

func (a *Agent) stateDirPath() string {
	if a.FileState != "" {
		return filepath.Dir(a.FileState)
	}
	return machine.Expand(state.StateDir())
}

func envHasKey(extra map[string]string, key string, caseInsensitive bool) bool {
	for k := range extra {
		if k == key || (caseInsensitive && strings.EqualFold(k, key)) {
			return true
		}
	}
	return false
}

func isNumericMajor(value string) bool {
	if value == "" {
		return false
	}
	for idx := 0; idx < len(value); idx++ {
		if value[idx] < '0' || value[idx] > '9' {
			return false
		}
	}
	return true
}

func (a *Agent) sideBySideDBSup(major string, forceIsolated bool, extra map[string]string) [][2]string {
	trimmed := strings.TrimSpace(major)
	if !isNumericMajor(trimmed) || trimmed == "1" {
		return nil
	}
	caseInsensitive := a.Goos == "windows"
	if envHasKey(extra, "OPENCODE_DB", caseInsensitive) || envHasKey(a.confEnv(), "OPENCODE_DB", caseInsensitive) {
		return nil
	}
	if !forceIsolated && !a.coexistingMajors() {
		return nil
	}
	dbPath := filepath.Join(a.stateDirPath(), "opencode-v"+trimmed+".db")
	return [][2]string{{"OPENCODE_DB", dbPath}}
}

func (a *Agent) driverForLaunch(bin, requestedMajor string) driver.Driver {
	if major := strings.TrimSpace(requestedMajor); isNumericMajor(major) {
		return driverByMajor(major)
	}
	return a.driverForBinary(bin)
}

func (a *Agent) pinLaunchMajorAndDBSup(conv *conversation, bin, requestedMajor string, env map[string]string) [][2]string {
	major := strings.TrimSpace(requestedMajor)
	if !isNumericMajor(major) {
		major = a.majorOfBinary(bin)
	}
	sup := a.sideBySideDBSup(major, false, env)
	if isNumericMajor(major) {
		a.Mu.Lock()
		conv.Major = driverByMajor(major).Major()
		conv.SetSpineToolVersionMajor(major)
		conv.SetSpineBinary(bin)
		conv.IsolatedDB = len(sup) > 0
		a.Mu.Unlock()
		a.persist()
	}
	return sup
}
