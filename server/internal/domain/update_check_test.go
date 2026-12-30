package domain

import (
	"testing"
	"time"
)

var updateNow = time.Date(2027, 3, 10, 12, 0, 0, 0, time.UTC)

func checkedRecord(version string) UpdateCheckRecord {
	return UpdateCheckRecord{}.Attempted(updateNow).Succeeded(updateNow, PublishedRelease{Version: version})
}

func TestEvaluateUpdateCompares(t *testing.T) {
	cases := []struct {
		current, latest string
		want            UpdateCheckState
	}{
		{"1.3.0", "1.4.0", UpdateCheckAvailable},
		{"v1.3.0", "1.3.1", UpdateCheckAvailable},
		{"1.9.0", "1.10.0", UpdateCheckAvailable},
		{"1.4.0", "1.4.0", UpdateCheckUpToDate},
		{"1.4.0+build.7", "1.4.0", UpdateCheckUpToDate},
		{"2.0.0", "1.9.9", UpdateCheckUpToDate},
		{"1.4.0-rc.2", "1.4.0", UpdateCheckAvailable},
		{"1.4.0-rc.2", "1.3.0", UpdateCheckUpToDate},
		{"dev", "1.4.0", UpdateCheckNotComparable},
		{"", "1.4.0", UpdateCheckNotComparable},
	}
	for _, c := range cases {
		got := EvaluateUpdate(true, c.current, checkedRecord(c.latest), updateNow)
		if got.State != c.want {
			t.Errorf("current %q, latest %q: state %q, want %q", c.current, c.latest, got.State, c.want)
		}
		wantRelease := c.want == UpdateCheckAvailable || c.want == UpdateCheckNotComparable
		if (got.Release != nil) != wantRelease {
			t.Errorf("current %q, latest %q: release %v, want present=%v", c.current, c.latest, got.Release, wantRelease)
		}
	}
}

func TestEvaluateUpdateNeverClaimsUpToDateWithoutAnAnswer(t *testing.T) {
	failedAt := updateNow.Add(time.Hour)
	failed := checkedRecord("1.3.0").Failed(failedAt).Failed(failedAt.Add(UpdateCheckPeriod))
	for name, c := range map[string]struct {
		record UpdateCheckRecord
		now    time.Time
		want   UpdateCheckState
		since  time.Time
	}{
		"nothing yet":           {UpdateCheckRecord{}, updateNow, UpdateCheckUnchecked, time.Time{}},
		"attempt in flight":     {UpdateCheckRecord{}.Attempted(updateNow), updateNow, UpdateCheckUnchecked, time.Time{}},
		"never answered":        {UpdateCheckRecord{}.Failed(failedAt), failedAt, UpdateCheckUnavailable, failedAt},
		"failing since a while": {failed, failedAt.Add(UpdateCheckPeriod), UpdateCheckUnavailable, failedAt},
		"stale answer":          {checkedRecord("1.3.0"), updateNow.Add(UpdateCheckStaleAfter + time.Second), UpdateCheckUnavailable, updateNow},
	} {
		got := EvaluateUpdate(true, "1.3.0", c.record, c.now)
		if got.State != c.want || !got.FailingSince.Equal(c.since) {
			t.Errorf("%s: %q since %v, want %q since %v", name, got.State, got.FailingSince, c.want, c.since)
		}
	}
}

func TestEvaluateUpdateKeepsAKnownNewerReleaseWhenFailing(t *testing.T) {
	got := EvaluateUpdate(true, "1.3.0", checkedRecord("1.4.0").Failed(updateNow), updateNow)
	if got.State != UpdateCheckUnavailable || got.Release == nil || got.Release.Version != "1.4.0" {
		t.Fatalf("status %+v, want unavailable with release 1.4.0", got)
	}
}

func TestEvaluateUpdateDisabled(t *testing.T) {
	got := EvaluateUpdate(false, "1.3.0", checkedRecord("1.4.0"), updateNow)
	if got.State != UpdateCheckDisabled || got.Release != nil {
		t.Fatalf("status %+v, want disabled without release", got)
	}
}

func TestUpdateCheckIsDueOnceAPeriod(t *testing.T) {
	record := UpdateCheckRecord{}.Attempted(updateNow)
	if record.Due(updateNow.Add(UpdateCheckPeriod - time.Second)) {
		t.Fatal("due again within the same day")
	}
	if !record.Due(updateNow.Add(UpdateCheckPeriod)) || !(UpdateCheckRecord{}).Due(updateNow) {
		t.Fatal("not due after a day, or on a first run")
	}
}

func TestNewStableRelease(t *testing.T) {
	const url = "https://example.test/notes"
	got, err := NewStableRelease("v1.4.0", false, updateNow, url)
	if err != nil || got.Version != "1.4.0" || got.NotesURL != url {
		t.Fatalf("stable release: %+v, %v", got, err)
	}
	for name, c := range map[string]struct {
		tag        string
		prerelease bool
		at         time.Time
		url        string
	}{
		"rc tag":        {"v1.4.0-rc.1", false, updateNow, url},
		"flagged":       {"v1.4.0", true, updateNow, url},
		"not a version": {"nightly", false, updateNow, url},
		"no date":       {"v1.4.0", false, time.Time{}, url},
		"script link":   {"v1.4.0", false, updateNow, "javascript:alert(1)"},
	} {
		if _, err := NewStableRelease(c.tag, c.prerelease, c.at, c.url); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}
