// The personal folder comes from HOME on Linux and macOS, and from USERPROFILE on Windows: a test that sets only one writes into the real folder on the other system.
// So every test calls Set, which sets both; TestHomeOnlyThroughSet refuses any other Setenv of HOME or USERPROFILE.
package testhome

// Only the part of testing.TB that Set needs: this package must not import testing.
type TB interface {
	Helper()
	Setenv(key, value string)
}

func Set(t TB, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
}
