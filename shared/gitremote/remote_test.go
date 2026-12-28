package gitremote

import "testing"

func TestNormalize(t *testing.T) {
	cases := []struct {
		name, in, want string
	}{
		{"https with credentials and port", "https://user:secret@forge.example.org:8443/Owner/Repo.git", "forge.example.org/owner/repo"},
		{"http with token and ip", "http://token@192.0.2.10:3000/org/app.git", "192.0.2.10/org/app"},
		{"ssh url with user and port", "ssh://git@192.0.2.10:7831/Owner/Sub/App.git", "192.0.2.10/owner/sub/app"},
		{"scp style", "git@forge.example.org:Owner/Repo.git", "forge.example.org/owner/repo"},
		{"bare host path", "forge.example.org/owner/repo", "forge.example.org/owner/repo"},
		{"bare host path with user", "git@forge.example.org/owner/repo", "forge.example.org/owner/repo"},
		{"git protocol", "git://github.com/org/project.git", "github.com/org/project"},
		{"host with trailing dot", "https://forge.example.org./owner/repo", "forge.example.org/owner/repo"},
		{"bare host with trailing dots", "forge.example.org../owner/repo", "forge.example.org/owner/repo"},
		{"backslashes in path", `https://forge.example.org/owner\repo.git`, "forge.example.org/owner/repo"},
		{"local absolute path", "/home/dev/repo", ""},
		{"local relative path", "../sibling.git", ""},
		{"home path", "~/repo.git", ""},
		{"file url", "file:///home/dev/repo.git", ""},
		{"windows backslash drive path", `C:\Users\dev\repo`, ""},
		{"windows forward slash drive path", "C:/Users/dev/repo", ""},
		{"drive letter alone", "C:", ""},
		{"host without path", "https://forge.example.org/", ""},
		{"empty", "", ""},
		{"blank", "   ", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Normalize(tc.in); got != tc.want {
				t.Errorf("Normalize(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
