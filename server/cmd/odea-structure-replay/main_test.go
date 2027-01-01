package main

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

func noEnvironment(string) string { return "" }

func TestReadConfig(t *testing.T) {
	now := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	complete := []string{"--structure", "plan.json", "--mapping", "map.json", "--postgres", "postgres://db"}
	settings, err := readConfig(append(complete, "--since", "2026-12-01"), noEnvironment, now, io.Discard)
	if err != nil || !settings.since.Equal(time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)) || !settings.until.Equal(now) {
		t.Fatalf("got %+v, %v", settings, err)
	}
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"no structure", nil, "--structure is required"},
		{"no start", complete, "--since is required"},
		{"a start that is not a date", append(complete, "--since", "yesterday"), "neither a date"},
		{"an end before the start", append(complete, "--since", "2026-12-02", "--until", "2026-12-01T10:00:00Z"), "must come before"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := readConfig(tc.args, noEnvironment, now, io.Discard); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestReadFilesSaysWhichFileIsWrong(t *testing.T) {
	folder := t.TempDir()
	write := func(name, text string) string {
		t.Helper()
		path := filepath.Join(folder, name)
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	plan := write("plan.json", `{"plan": {
		"seats": [{"key": "desk", "name": "Desk", "held_by": 1, "levels": {"highest": "expert"}, "sessions_end": "when_stopped"}],
		"threads": [{"key": "office", "name": "Office", "goal": "Work of {name}.", "end": {"kind": "never"}, "participants": [
			{"party": "owner", "entry": "present"}, {"party": "seat", "seat": "desk", "entry": "present"}
		]}]
	}}`)
	mapping := write("map.json", `{"sessions": {"aaaa1": "desk"}}`)
	wrong := write("wrong.json", `{"sessions": {"aaaa1": "roof"}}`)
	if _, read, err := readFiles(config{structurePath: plan, mappingPath: mapping}); err != nil || read.Sessions["aaaa1"] != "desk" {
		t.Fatalf("got %+v, %v", read, err)
	}
	if _, _, err := readFiles(config{structurePath: plan, mappingPath: wrong}); err == nil || !strings.Contains(err.Error(), "wrong.json") {
		t.Errorf("got %v, want the name of the wrong mapping", err)
	}
	if _, _, err := readFiles(config{structurePath: mapping, mappingPath: mapping}); err == nil || !strings.Contains(err.Error(), "map.json") {
		t.Errorf("got %v, want the name of the wrong structure", err)
	}
}

func TestWriteReport(t *testing.T) {
	start := time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)
	report := domain.StructureReplayReport{
		Since: start, Until: start.AddDate(0, 0, 1),
		Answers: []domain.StructureReplayAnswer{
			{
				Gesture: domain.StructureGestureOpenThread, Verdict: domain.StructureVerdictNo, Reason: domain.StructureReasonLimitReached,
				Ground: domain.StructureGround{Seat: domain.SeatConstraintOpensThreads}, Count: 4,
				Examples: []domain.StructureReplayExample{{At: start, Thread: 12, Why: "Two threads are open."}},
			},
			{Gesture: domain.StructureGestureCloseThread, Verdict: domain.StructureVerdictYes, Reason: domain.StructureReasonForeseen, Count: 9},
		},
		NotJudged:    []domain.StructureReplayGap{{Gesture: domain.StructureGestureRenameThread, Cause: domain.StructureReplayAuthorUnknown, Count: 2}},
		Unclassified: []domain.StructureReplayThread{{Thread: 31, OpenedBy: "desk", Gestures: 5}},
		Responses: []domain.StructureReplayResponse{{
			Asking: domain.CrewMember{Party: domain.PlanPartySeat, Seat: "desk"}, Asked: domain.CrewMember{Party: domain.PlanPartyOwner},
			Requests: 3, Answered: 2, Median: 90 * time.Minute, Slow: 20 * time.Second,
		}},
	}
	var out bytes.Buffer
	if err := writeReport(&out, report); err != nil {
		t.Fatal(err)
	}
	compact := strings.Join(strings.Fields(out.String()), " ")
	for _, want := range []string{
		"9 allowed, 0 needing an agreement, 4 refused", "seat opens_threads open_thread limit_reached 4",
		"2026-12-02 09:30 UTC, #12, open_thread: Two threads are open.", "rename_thread author_unknown 2",
		"#31 desk 5", "opened by Odea none", "owner desk 3 2 1h30m 20s", "Not measured",
		"reinforce a seat, or pass a late request up", "after the end of their session", "whose list of choices is empty",
	} {
		if !strings.Contains(compact, want) {
			t.Errorf("the report lacks %q:\n%s", want, out.String())
		}
	}
}
