package cursor

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const fakeAuthToken = "e30.eyJzdWIiOiJhdXRoMHx1c2VyLXRlc3QifQ.signature-secrete"

func TestAuthPaths(t *testing.T) {
	tests := []struct {
		goos, home, xdg, appdata, expected string
	}{
		{"linux", "/home/emma", "", "", "/home/emma/.config/cursor/auth.json"},
		{"linux", "/home/emma", "/conf", "", "/conf/cursor/auth.json"},
		{"darwin", "/Users/emma", "/ignore", "", "/Users/emma/.cursor/auth.json"},
		{"windows", `C:\Users\emma`, "", "", `C:\Users\emma\AppData\Roaming\Cursor\auth.json`},
		{"windows", `C:\Users\emma`, "", `D:\Profils\Emma`, `D:\Profils\Emma\Cursor\auth.json`},
	}
	for _, tt := range tests {
		if got := authPathFor(tt.goos, tt.home, tt.xdg, tt.appdata); got != filepath.FromSlash(tt.expected) {
			t.Errorf("%s : %q, attendu %q", tt.goos, got, tt.expected)
		}
	}
}

func TestTokenReadWithoutChangingFileOrLeaking(t *testing.T) {
	p := filepath.Join(t.TempDir(), "auth.json")
	if err := os.WriteFile(p, []byte(`{"accessToken":"`+fakeAuthToken+`"}`), 0o400); err != nil {
		t.Fatal(err)
	}
	j, err := readToken(p)
	if err != nil || j != fakeAuthToken {
		t.Fatal("jeton factice non lu", err)
	}
	if st, err := os.Stat(p); runtime.GOOS != "windows" && (err != nil || st.Mode().Perm() != 0o400) {
		t.Fatalf("droits modifiés : %v, %v", st, err)
	}
	if err := os.Chmod(p, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(`{ "`+fakeAuthToken), 0o400); err != nil {
		t.Fatal(err)
	}
	_, err = readToken(p)
	if err == nil || strings.Contains(err.Error(), fakeAuthToken) {
		t.Fatalf("erreur divulgue le contenu : %v", err)
	}
}
