package apiv3

import (
	"encoding/json"
	"testing"
)

func TestDecodeStoredRepositoryReadsDeclaredToApprove(t *testing.T) {
	cases := map[string]bool{
		`{"name": "a", "path": "/a", "to_approve": true}`:                          true,
		`{"name": "a", "path": "/a", "to_approve": false}`:                         false,
		`{"name": "a", "path": "/a"}`:                                              false,
		`{"name": "a", "path": "/a", "needs_approval": true}`:                      true,
		`{"name": "a", "path": "/a", "to_approve": false, "needs_approval": true}`: false,
	}
	for raw, want := range cases {
		repo, text := DecodeStoredRepository(json.RawMessage(raw))
		if text != "" {
			t.Fatalf("%s: read as text %q, want an object", raw, text)
		}
		if repo.Name != "a" || repo.Path != "/a" {
			t.Errorf("%s: name and path read as %q %q", raw, repo.Name, repo.Path)
		}
		if repo.ToApprove != want {
			t.Errorf("%s: ToApprove = %v, want %v", raw, repo.ToApprove, want)
		}
	}
}
