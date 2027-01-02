package connector

import (
	"testing"

	"odea/connector/internal/contract"
	"odea/shared/toolcompat"
)

type fakeMultiMajorTool struct {
	name   string
	inst   *contract.Installation
	majors []contract.InstalledMajor
	tested toolcompat.VersionRange
}

func (f *fakeMultiMajorTool) Name() string                                        { return f.name }
func (f *fakeMultiMajorTool) ShortName() string                                   { return f.name }
func (f *fakeMultiMajorTool) Label() string                                       { return f.name }
func (f *fakeMultiMajorTool) DetectInstallation() (*contract.Installation, error) { return f.inst, nil }
func (f *fakeMultiMajorTool) DetectMajors() ([]contract.InstalledMajor, error)    { return f.majors, nil }
func (f *fakeMultiMajorTool) TestedRange() toolcompat.VersionRange                { return f.tested }
func (f *fakeMultiMajorTool) LocalSession(contract.SessionRef) (*contract.LocalSession, *contract.No) {
	return nil, &contract.No{Reason: "none"}
}
func (f *fakeMultiMajorTool) Version(*contract.LocalSession) string { return "" }

func TestDetectAndDeclareInstalledMajors(t *testing.T) {
	t.Run("omits installed_majors when only one major is present", func(t *testing.T) {
		tool := &fakeMultiMajorTool{
			name:   "opencode",
			inst:   &contract.Installation{Tool: "opencode", Binary: "/bin/opencode", Version: "1.19.6"},
			majors: []contract.InstalledMajor{{Major: "1", Version: "1.19.6", Binary: "/bin/opencode"}},
			tested: toolcompat.Tested("opencode"),
		}
		inst, err := detectOn(tool)
		if err != nil || inst == nil {
			t.Fatalf("detectOn: %v %+v", err, inst)
		}
		entry := DeclarationInstallation{Tool: "opencode"}
		applyTestedRange(&entry, compatibilityView(tool, inst))
		applyInstalledMajors(&entry, inst)
		if len(entry.InstalledMajors) != 0 {
			t.Fatalf("expected omitted installed_majors for single major, got %+v", entry.InstalledMajors)
		}
	})

	t.Run("emits installed_majors and resolves binary strictly from detected majors", func(t *testing.T) {
		tool := &fakeMultiMajorTool{
			name: "opencode",
			inst: &contract.Installation{Tool: "opencode", Binary: "/usr/local/bin/opencode", Version: "1.19.6"},
			majors: []contract.InstalledMajor{
				{Major: "1", Version: "1.19.6", Binary: "/usr/local/bin/opencode"},
				{Major: "2", Version: "2.7.0", Binary: "/usr/local/bin/opencode2"},
				{Major: "3", Version: "3.0.0", Binary: "/usr/local/bin/opencode3"},
			},
			tested: toolcompat.Tested("opencode"),
		}
		inst, err := detectOn(tool)
		if err != nil || inst == nil || len(inst.Majors) != 3 {
			t.Fatalf("detectOn: %v %+v", err, inst)
		}
		entry := DeclarationInstallation{Tool: "opencode"}
		applyTestedRange(&entry, compatibilityView(tool, inst))
		applyInstalledMajors(&entry, inst)
		if len(entry.InstalledMajors) != 3 {
			t.Fatalf("expected 3 installed_majors, got %+v", entry.InstalledMajors)
		}
		if !entry.InstalledMajors[0].IsDefault || entry.InstalledMajors[0].UntestedMajor {
			t.Fatalf("major 1 flags unexpected: %+v", entry.InstalledMajors[0])
		}
		if entry.InstalledMajors[1].IsDefault || entry.InstalledMajors[1].UntestedMajor {
			t.Fatalf("major 2 flags unexpected: %+v", entry.InstalledMajors[1])
		}
		if entry.InstalledMajors[2].IsDefault || !entry.InstalledMajors[2].UntestedMajor {
			t.Fatalf("major 3 flags unexpected: %+v", entry.InstalledMajors[2])
		}

		conn := &Connector{installations: map[string]*contract.Installation{"opencode": inst}}
		bin, errRes := conn.resolveLaunchMajorBinary("opencode", "2", "/fallback")
		if errRes != nil || bin != "/usr/local/bin/opencode2" {
			t.Fatalf("major 2 binary: got (%q, %+v)", bin, errRes)
		}
		_, errRes = conn.resolveLaunchMajorBinary("opencode", "4", "/fallback")
		if errRes == nil || errRes.Status != "rejected" {
			t.Fatalf("missing major 4 should reject, got %+v", errRes)
		}
	})

	t.Run("rejects invalid major strings, unknown installation, and unconfirmed single major", func(t *testing.T) {
		conn := &Connector{installations: map[string]*contract.Installation{}}
		for _, bad := range []string{"../2", "2/../../evil", `2\evil`, "v2", " 2"} {
			if _, errRes := conn.resolveLaunchMajorBinary("opencode", bad, "/fallback"); errRes == nil || errRes.Status != "rejected" {
				t.Fatalf("bad targetMajor %q must reject, got %+v", bad, errRes)
			}
		}
		if _, errRes := conn.resolveLaunchMajorBinary("opencode", "2", "/fallback"); errRes == nil || errRes.Status != "rejected" {
			t.Fatalf("nil installation with targetMajor must reject, got %+v", errRes)
		}
		conn.installations["opencode"] = &contract.Installation{Tool: "opencode", Binary: "/bin/opencode"}
		if _, errRes := conn.resolveLaunchMajorBinary("opencode", "2", "/fallback"); errRes == nil || errRes.Status != "rejected" {
			t.Fatalf("unknown local major must reject, got %+v", errRes)
		}
		conn.installations["opencode"].Compatibility.Major = "2"
		bin, errRes := conn.resolveLaunchMajorBinary("opencode", "2", "/fallback")
		if errRes != nil || bin != "/fallback" {
			t.Fatalf("confirmed single major 2 should succeed, got (%q, %+v)", bin, errRes)
		}
	})
}
