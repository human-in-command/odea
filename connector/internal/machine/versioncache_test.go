package machine

import (
	"testing"
	"time"
)

func TestVersionCacheReReadsOnStampOrTTLChange(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 2, 4, 0, 0, 0, time.UTC)
	stamp := BinaryStamp{
		Binary:   "/bin/tool",
		Resolved: "/opt/v1/tool",
		Size:     100,
		ModTime:  now.Add(-time.Minute),
	}
	present := true
	version := "1.19.6"
	reads := 0

	cache := &VersionCache{
		Stamp: func(string) (BinaryStamp, bool) { return stamp, present },
		Now:   func() time.Time { return now },
	}
	read := func() string {
		reads++
		return version
	}

	if got := cache.Read("/bin/tool", read); got != "1.19.6" || reads != 1 {
		t.Fatalf("first read = (%q, %d), want (1.19.6, 1)", got, reads)
	}
	if got := cache.Read("/bin/tool", read); got != "1.19.6" || reads != 1 {
		t.Fatalf("cached read = (%q, %d), want (1.19.6, 1)", got, reads)
	}

	stamp.Resolved = "/opt/v2/tool"
	version = "2.7.0"
	if got := cache.Read("/bin/tool", read); got != "2.7.0" || reads != 2 {
		t.Fatalf("after symlink switch = (%q, %d), want (2.7.0, 2)", got, reads)
	}

	stamp.Size = 200
	version = "2.7.1"
	if got := cache.Read("/bin/tool", read); got != "2.7.1" || reads != 3 {
		t.Fatalf("after size change = (%q, %d), want (2.7.1, 3)", got, reads)
	}

	now = now.Add(VersionCacheTTL)
	version = "2.7.2"
	if got := cache.Read("/bin/tool", read); got != "2.7.2" || reads != 4 {
		t.Fatalf("after TTL = (%q, %d), want (2.7.2, 4)", got, reads)
	}

	present = false
	if got := cache.Read("/bin/tool", read); got != "" || reads != 4 {
		t.Fatalf("after removal = (%q, %d), want ('', 4)", got, reads)
	}
	present = true
	version = "2.8.0"
	if got := cache.Read("/bin/tool", read); got != "2.8.0" || reads != 5 {
		t.Fatalf("after reappearance = (%q, %d), want (2.8.0, 5)", got, reads)
	}
}
