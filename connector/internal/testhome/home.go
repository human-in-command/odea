// Package testhome points a test at a fake personal folder.
//
// The connector reads the personal folder from HOME on Linux and macOS, and
// from USERPROFILE on Windows (os.UserHomeDir). A test that sets only one of
// them writes into the real personal folder on the other system. Every test
// therefore calls Set, which sets both, and TestHomeOnlyThroughSet refuses any
// other Setenv of HOME or USERPROFILE in a test.
package testhome

// TB is the part of testing.TB that Set needs. It keeps this package, which
// tests import, free of the testing package.
type TB interface {
	Helper()
	Setenv(key, value string)
}

// Set makes dir the personal folder for the rest of the test: HOME and
// USERPROFILE both, restored when the test ends.
func Set(t TB, dir string) {
	t.Helper()
	t.Setenv("HOME", dir)
	t.Setenv("USERPROFILE", dir)
}
