package machine

import "testing"

// Same key as the server's `cle_depot` (a wire contract): POSIX paths as is; Windows paths with backslashes, without case;
// never `/` nor a drive root.
func TestRepositoryKey(t *testing.T) {
	for p, expected := range map[string]string{
		"/home/alice/demo-ops":                  "/home/alice/demo-ops",
		"/home/alice/demo-ops/":                 "/home/alice/demo-ops",
		`C:\Sources\Agregio\Scale Vpp\dispatch`: `c:\sources\agregio\scale vpp\dispatch`,
		"c:/sources/agregio/scale vpp/DISPATCH": `c:\sources\agregio\scale vpp\dispatch`,
		"/c/src":                                "/c/src",
		"/":                                     "",
		`C:\`:                                   "",
		"D:/":                                   "",
		"relatif":                               "",
		"":                                      "",
	} {
		if g := RepositoryKey(p); g != expected {
			t.Errorf("CleDepot(%q) = %q, attendu %q", p, g, expected)
		}
	}
}

func TestUnderRepositoryRoot(t *testing.T) {
	roots := []string{"/h", `C:\Sources`, "/"}
	for key, expected := range map[string]string{
		"/h/a":                 "/h",
		"/hh/a":                "/",
		`c:\sources\agregio\x`: `C:\Sources`,
		`c:\sourcesx\y`:        "",
		`d:\sources\x`:         "",
	} {
		r, ok := UnderRepositoryRoot(key, roots)
		if r != expected || ok != (expected != "") {
			t.Errorf("SousRacineDepot(%q) = %q %v, attendu %q", key, r, ok, expected)
		}
	}
	if _, ok := UnderRepositoryRoot("/h/a", []string{"/hh"}); ok {
		t.Error("par composants")
	}
}
