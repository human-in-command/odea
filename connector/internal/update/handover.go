package update

// On Windows the hourly restart starts a child process outside the scheduled task, which `schtasks /End` no longer reaches: the new instance finds the lock held and stops, and each stop counts as a failed start.
// The ping's `connector` field is the socket version (`1`), never the binary's: only the semver `version` field counts (PingVersion, from 0.1.40).
// The new instance retries the lock during LockRetakeTimeout, long enough for a holder that exits on its own.

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

func CompareVersions(a, b string) (int, bool) {
	if !reVersion.MatchString(a) || !reVersion.MatchString(b) {
		return 0, false
	}
	na, pa, _ := strings.Cut(a, "-")
	nb, pb, _ := strings.Cut(b, "-")
	xa, xb := strings.Split(na, "."), strings.Split(nb, ".")
	for i := range 3 {
		ia, _ := strconv.Atoi(xa[i])
		ib, _ := strconv.Atoi(xb[i])
		if ia != ib {
			if ia < ib {
				return -1, true
			}
			return 1, true
		}
	}
	switch {
	case pa == pb:
		return 0, true
	case pa == "":
		return 1, true
	case pb == "":
		return -1, true
	}
	return comparePreRelease(pa, pb), true
}

func comparePreRelease(a, b string) int {
	xa, xb := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < len(xa) && i < len(xb); i++ {
		na, ea := strconv.Atoi(xa[i])
		nb, eb := strconv.Atoi(xb[i])
		switch {
		case ea == nil && eb == nil:
			if na != nb {
				if na < nb {
					return -1
				}
				return 1
			}
		case ea == nil:
			return -1
		case eb == nil:
			return 1
		case xa[i] != xb[i]:
			if xa[i] < xb[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(xa) < len(xb):
		return -1
	case len(xa) > len(xb):
		return 1
	}
	return 0
}

func Older(a, b string) bool {
	r, ok := CompareVersions(a, b)
	return ok && r < 0
}

// Only a binary in the bin folder is terminated: `agora`, `odea.exe`, or the `.precedent` and `.ancien-*` copies the update keeps.
// The match is case-insensitive, and `/` and `\` count alike (Windows).
func AgoraImage(path, bin string) bool {
	norm := func(s string) string { return strings.ToLower(strings.ReplaceAll(s, `\`, "/")) }
	p, b := norm(path), strings.TrimRight(norm(bin), "/")
	if p == "" || b == "" || strings.Contains(p, "/../") || strings.Contains(p, "/./") {
		return false
	}
	i := strings.LastIndex(p, "/")
	if i < 0 || p[:i] != b {
		return false
	}
	name := p[i+1:]
	for _, base := range []string{"odea.exe", "odea", "agora.exe", "agora"} {
		if name == base || strings.HasPrefix(name, base+".precedent") || strings.HasPrefix(name, base+".ancien-") {
			return true
		}
	}
	return false
}

func ReadLockPID(raw []byte) int {
	p, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || p <= 0 {
		return 0
	}
	return p
}

type Holder struct {
	PID            int
	Self           int
	ImageInBin     bool
	Created        time.Time
	SocketVersion  string
	ShutdownSignal bool
	RequestMade    bool
	Missing        bool
}

type Action int

const (
	Refuse Action = iota
	// Sends the `arreter` signal through the socket, then waits for the lock.
	// The name is a wire value of the socket protocol: it must not change.
	RequestShutdown
	Finish
	Wait
)

func (g Action) String() string {
	switch g {
	case RequestShutdown:
		return "request shutdown"
	case Finish:
		return "terminate"
	case Wait:
		return "wait"
	}
	return "refuse"
}

type Decision struct {
	Action        Action
	HolderVersion string
	Reason        string
}

// Pids below this are system processes (on Windows: 0 and 4).
const systemPID = 8

func DecideHandover(v string, d Holder, e State) Decision {
	if d.PID <= systemPID {
		return Decision{Refuse, "", fmt.Sprintf("unreadable holder pid (%d)", d.PID)}
	}
	if d.PID == d.Self {
		return Decision{Refuse, "", "holder is this instance itself"}
	}
	if d.Missing {
		return Decision{Wait, "", fmt.Sprintf("pid %d no longer exists: stale lock, reclaimed as soon as the OS releases it", d.PID)}
	}
	vd := d.SocketVersion
	if !reVersion.MatchString(vd) {
		vd = "" // "1": the version of the local socket, not that of the binary
	}
	if vd == "" && e.Trial == v && e.Previous != "" && !d.Created.IsZero() && !e.Since.IsZero() && d.Created.Before(e.Since) {
		// Started before the binary was replaced: it still runs the replaced version.
		vd = e.Previous
	}
	if vd == "" {
		return Decision{Refuse, "", "unknown holder version (its socket does not report it, and it was not started before the trial install)"}
	}
	r, ok := CompareVersions(vd, v)
	switch {
	case !ok:
		return Decision{Refuse, vd, fmt.Sprintf("unreadable version (%s, this instance %s)", vd, v)}
	case r == 0:
		return Decision{Refuse, vd, "same version"}
	case r > 0:
		return Decision{Refuse, vd, "holder is a newer version (" + vd + ")"}
	}
	if d.ShutdownSignal && !d.RequestMade {
		return Decision{RequestShutdown, vd, "older version (" + vd + "), supports graceful shutdown"}
	}
	if !d.ImageInBin {
		return Decision{Refuse, vd, fmt.Sprintf("older version (%s), but pid %d binary is not an odea from ~/.odea/bin: never terminated", vd, d.PID)}
	}
	if d.RequestMade {
		return Decision{Finish, vd, "older version (" + vd + "), shutdown request had no effect"}
	}
	return Decision{Finish, vd, "older version (" + vd + "), no graceful shutdown"}
}

// Accepts the stop request only for a strictly newer version.
func AcceptShutdown(self, purpose string) (bool, string) {
	r, ok := CompareVersions(self, purpose)
	switch {
	case !ok:
		return false, fmt.Sprintf("unreadable version (%q, requested for %q)", self, purpose)
	case r < 0:
		return true, "stopping to make room for " + purpose
	case r == 0:
		return false, "same version (" + self + ")"
	}
	return false, fmt.Sprintf("requested for %s, older than this instance (%s)", purpose, self)
}

// A start that stops on the lock is not a failed start: it did not start, so it is not counted.
func AtStartupLock(e State, v string, now time.Time, lockTaken bool) (State, bool) {
	if !lockTaken {
		return e, false
	}
	return AtStartup(e, v, now)
}

func FallbackReason(e State, now time.Time) string {
	if len(e.Startups) > MaxCrashes {
		return fmt.Sprintf("%d startups in less than %s", len(e.Startups), CrashWindow)
	}
	return fmt.Sprintf("not ready %d s after installation", int(now.Sub(e.Since).Seconds()))
}

type pingReply struct {
	Version string `json:"version"`
}

// Reads only the `version` field (semver, from 0.1.40): the `connector` field is the socket version (`1`), never the binary's.
func PingVersion(rep any) string {
	if rep == nil {
		return ""
	}
	raw, err := json.Marshal(rep)
	if err != nil {
		return ""
	}
	var p pingReply
	if json.Unmarshal(raw, &p) != nil {
		return ""
	}
	if reVersion.MatchString(p.Version) {
		return p.Version
	}
	return ""
}

const (
	LockRetakeTimeout     = 30 * time.Second
	WaitShutdownRequested = 15 * time.Second
	handoverStep          = 250 * time.Millisecond
)

type HandoverActions interface {
	TakeLock() bool
	Observed() Holder
	RequestShutdown()
	// Terminates this pid only if it still holds the lock.
	Finish(pid int) error
	Now() time.Time
	Sleep(time.Duration)
	Journal(string)
}

type Handover struct {
	Taken    bool
	Decision Decision
	Holder   Holder
}

// Stop is requested once, and the holder terminated once (after WaitShutdownRequested, if a stop was requested), never more.
// The lock is only ever taken through TakeLock: never two connectors at once.
func HandOver(v string, g HandoverActions, e State) Handover {
	end := g.Now().Add(LockRetakeTimeout)
	requests := map[int]time.Time{}
	terminated := map[int]bool{}
	var r Handover
	said := ""
	for {
		if g.TakeLock() {
			r.Taken = true
			g.Journal(takenLine(v, r))
			return r
		}
		now := g.Now()
		if !now.Before(end) {
			return r
		}
		det := g.Observed()
		when, requested := requests[det.PID]
		det.RequestMade = requested && now.Sub(when) >= WaitShutdownRequested
		d := DecideHandover(v, det, e)
		r.Decision, r.Holder = d, det
		if key := fmt.Sprint(det.PID, d.Action, d.Reason); key != said {
			said = key
			g.Journal(decisionLine(det, d))
		}
		switch {
		case d.Action == RequestShutdown && !requested:
			requests[det.PID] = now
			g.RequestShutdown()
		case d.Action == Finish && !terminated[det.PID]:
			terminated[det.PID] = true
			if err := g.Finish(det.PID); err != nil {
				g.Journal(fmt.Sprintf("handover: cannot stop pid %d (%v); retrying lock until deadline", det.PID, err))
			}
		}
		g.Sleep(handoverStep)
	}
}

func decisionLine(det Holder, d Decision) string {
	switch d.Action {
	case RequestShutdown:
		return fmt.Sprintf("handover: connector %s (pid %d) holds the lock; shutdown requested via socket (%s)", d.HolderVersion, det.PID, d.Reason)
	case Finish:
		return fmt.Sprintf("handover: connector %s (pid %d) holds the lock; terminating it (%s)", d.HolderVersion, det.PID, d.Reason)
	}
	return fmt.Sprintf("handover: lock held by pid %d (%s); retrying lock for %d s", det.PID, d.Reason, int(LockRetakeTimeout.Seconds()))
}

func takenLine(v string, r Handover) string {
	d, det := r.Decision, r.Holder
	switch {
	case det.PID == 0:
		return "handover complete: lock released"
	case d.Action == Finish:
		return fmt.Sprintf("handover complete: this instance (%s, pid %d) replaces connector %s (pid %d, terminated)", v, det.Self, d.HolderVersion, det.PID)
	case d.Action == RequestShutdown:
		return fmt.Sprintf("handover complete: connector %s (pid %d) stopped on request", d.HolderVersion, det.PID)
	}
	return fmt.Sprintf("handover complete: lock released (holder pid %d exited on its own)", det.PID)
}
