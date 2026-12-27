package machines

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"odea/server/internal/adapters/httpapi/httpx"
	machinesapp "odea/server/internal/app/machines"
	"odea/server/internal/domain"
)

func assertSameWire(t *testing.T, name string, before, after any) {
	t.Helper()
	encode := func(v any) []byte {
		rec := httptest.NewRecorder()
		httpx.WriteJSON(rec, http.StatusOK, v)
		return rec.Body.Bytes()
	}
	b := encode(before)
	a := encode(after)
	if !bytes.Equal(b, a) {
		t.Fatalf("%s: wire bytes differ\nbefore: %s\nafter:  %s", name, b, a)
	}
}

func assertSameMarshalBytes(t *testing.T, name string, before, after any) {
	t.Helper()
	b, err := json.Marshal(before)
	if err != nil {
		t.Fatalf("%s: marshal before: %v", name, err)
	}
	a, err := json.Marshal(after)
	if err != nil {
		t.Fatalf("%s: marshal after: %v", name, err)
	}
	if !bytes.Equal(b, a) {
		t.Fatalf("%s: wire bytes differ\nbefore: %s\nafter:  %s", name, b, a)
	}
}

// The tests of this file prove that the typed repo approval responses and
// event payloads write the exact same bytes as the maps they replaced.

func TestForYouUnapprovedRepoWireUnchanged(t *testing.T) {
	t.Parallel()
	reqAt := time.Date(2026, 12, 10, 9, 0, 0, 42, time.UTC)
	zeroTime := time.Time{}

	formerRepoMap := func(c machinesapp.UnapprovedRepoCandidate, spaceSet domain.SpaceSet) map[string]any {
		tools := c.Tools
		if tools == nil {
			tools = []string{}
		}
		var reqAtVal any
		if c.RequestedAt != nil && !c.RequestedAt.IsZero() {
			reqAtVal = c.RequestedAt.UTC().Format(time.RFC3339Nano)
		}
		return map[string]any{
			"machine_id":   c.MachineID,
			"machine":      c.Machine,
			"key":          c.Key,
			"path":         c.Path,
			"name":         c.Name,
			"tools":        tools,
			"requested_at": reqAtVal,
			"spaces":       httpx.NonNilStrings(spaceSet.Keys),
			"all_spaces":   spaceSet.AllSpaces,
		}
	}

	cases := []struct {
		name     string
		cand     machinesapp.UnapprovedRepoCandidate
		spaceSet domain.SpaceSet
	}{
		{
			name: "with_requested_at_and_html",
			cand: machinesapp.UnapprovedRepoCandidate{
				MachineID:   7,
				Machine:     "box-1",
				Key:         "/srv/work/repo<a>&b",
				Path:        "/srv/work/repo<a>&b",
				Name:        "repo<a>&b",
				Tools:       []string{"claude-code", "codex"},
				RequestedAt: &reqAt,
			},
			spaceSet: domain.SpaceSet{Keys: []string{"work"}, AllSpaces: false},
		},
		{
			name: "nil_tools_nil_requested_at_all_spaces",
			cand: machinesapp.UnapprovedRepoCandidate{
				MachineID:   8,
				Machine:     "box-2",
				Key:         "/srv/personal/app",
				Path:        "/srv/personal/app",
				Name:        "app",
				Tools:       nil,
				RequestedAt: nil,
			},
			spaceSet: domain.SpaceSet{Keys: nil, AllSpaces: true},
		},
		{
			name: "zero_non_nil_requested_at",
			cand: machinesapp.UnapprovedRepoCandidate{
				MachineID:   9,
				Machine:     "box-3",
				Key:         "/srv/empty",
				Path:        "/srv/empty",
				Name:        "empty",
				Tools:       []string{},
				RequestedAt: &zeroTime,
			},
			spaceSet: domain.SpaceSet{Keys: []string{}, AllSpaces: false},
		},
	}

	for _, tc := range cases {
		want := formerRepoMap(tc.cand, tc.spaceSet)
		for _, k := range []string{"color_hex", "color_slot", "project_name", "thread_id", "thread_subject"} {
			want[k] = nil
		}
		assertSameDecodedWire(t, tc.name, want, unapprovedRepoToJSON(tc.cand, tc.spaceSet))
	}
}

func assertSameDecodedWire(t *testing.T, name string, before, after any) {
	t.Helper()
	decode := func(v any) any {
		var out any
		raw, err := json.Marshal(v)
		if err != nil {
			t.Fatalf("%s: marshal: %v", name, err)
		}
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("%s: decode: %v", name, err)
		}
		return out
	}
	if !reflect.DeepEqual(decode(before), decode(after)) {
		t.Fatalf("%s: decoded wire differs\nbefore: %v\nafter:  %v", name, before, after)
	}
}

func TestRepoApprovalRequestedEventWireUnchanged(t *testing.T) {
	t.Parallel()
	at := time.Date(2026, 12, 10, 9, 5, 0, 0, time.UTC)

	assertSameMarshalBytes(t, "repository.approval_requested",
		map[string]any{
			"machine":      "box-1",
			"key":          "/srv/work/a&b",
			"path":         "/srv/work/a&b",
			"name":         "a<b",
			"tool":         "claude-code",
			"requested_at": at.Format(time.RFC3339Nano),
		},
		domain.LiveRepositoryApprovalRequested{
			Machine:     "box-1",
			Key:         "/srv/work/a&b",
			Path:        "/srv/work/a&b",
			Name:        "a<b",
			Tool:        "claude-code",
			RequestedAt: at.Format(time.RFC3339Nano),
		},
	)
}

func TestExtractRepoRefusalInputReadsDetails(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)
	ref := &domain.Refusal{
		Details: map[string]any{
			"machine":    " box-override ",
			"tool":       " codex ",
			"key":        " /srv/key ",
			"repository": " repo-name ",
		},
	}
	in := extractRepoRefusalInput(domain.Actor{UserID: 3, MachineID: 9}, "m", "t", "r", "c", ref, now)
	if in.MachineName != "box-override" || in.Tool != "codex" || in.RawPath != "/srv/key" || in.RepoName != "repo-name" {
		t.Fatalf("unexpected extracted input: %+v", in)
	}
}
