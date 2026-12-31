package update

// Taking over from an older instance (Windows).
//
// On Windows the hourly restart starts a child process outside the scheduled
// task, which `schtasks /End` no longer reaches: the new instance finds the
// lock held and stops, and each stop counts as a failed start.
// The "connector" field of the ping is the socket version ("1"), never the
// binary's: only a semver "version" field counts (PingVersion, from 0.1.40).
// The new instance retries the lock during LockRetakeTimeout, long enough for
// a holder that exits on its own.
// This file is the pure decision; the operations live in cmd/odea.

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// CompareVersions: -1, 0 or 1 depending on whether a precedes, equals or
// follows b (major.minor.patch, numeric; a "-x" pre-release precedes its
// version). ok false if either is unreadable.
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

// comparePreRelease orders two pre-release strings like SemVer: dot-separated
// identifiers, numeric ones compared as numbers (rc.2 before rc.10), a numeric
// identifier before an alphanumeric one, a shorter list before a longer one
// that starts with it.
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

// Older: a is readable and strictly older than b.
func Older(a, b string) bool {
	r, ok := CompareVersions(a, b)
	return ok && r < 0
}

// AgoraImage: is `chemin` (the executable of a process) an odea binary
// placed in the `bin` folder (agora, odea.exe, or what the update keeps of
// it: .precedent, .ancien-*)? Case-insensitive, `/` and `\` treated alike
// (Windows). Nothing else is ever terminated.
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

// ReadLockPID: the pid written in the lock by its holder (0: unreadable).
func ReadLockPID(raw []byte) int {
	p, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || p <= 0 {
		return 0
	}
	return p
}

// Holder: what is known about the process that holds the lock.
type Holder struct {
	PID            int       // read from the lock
	Self           int       // the pid of the deciding instance
	ImageInBin     bool      // AgoraImage of its executable
	Created        time.Time // its creation (zero: unknown)
	SocketVersion  string    // the version the socket says ("": silent)
	ShutdownSignal bool      // the socket knows the "arreter" signal
	RequestMade    bool      // the stop has already been requested, without effect
	Missing        bool      // the pid of the lock no longer exists (or has finished)
}

// Action: what the new instance does about the held lock.
type Action int

const (
	// Refuse: stop, as before ("another connector is running").
	Refuse Action = iota
	// RequestShutdown: "arreter" signal through the socket, then wait for the
	// lock.
	RequestShutdown
	// Finish: terminate the holding process, then wait for the lock.
	Finish
	// Wait: the holder no longer exists; the lock is stale, taken back
	// as soon as the system releases it.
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

// Decision: the operation, the holder's version ("": unknown) and why.
type Decision struct {
	Action        Action
	HolderVersion string
	Reason        string
}

// systemPID: below it, system processes (Windows: 0 and 4).
const systemPID = 8

// DecideHandover: the instance of version `v` could not take the lock; what
// to do about its holder `d`? `e`: the state of the update.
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
		// Started before the binary was replaced: it runs the replaced
		// version.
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

// AcceptShutdown: does the connector in version `self` accept to stop to leave
// its place to `purpose` ("arreter" signal)? Only for a strictly newer version.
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

// AtStartupLock: AtStartup, counted only if the start took the
// single-instance lock. An instance that stops on the lock has not "failed"
// its start: it did not start.
func AtStartupLock(e State, v string, now time.Time, lockTaken bool) (State, bool) {
	if !lockTaken {
		return e, false
	}
	return AtStartup(e, v, now)
}

// FallbackReason: why AtStartup asked for the rollback, for the log.
func FallbackReason(e State, now time.Time) string {
	if len(e.Startups) > MaxCrashes {
		return fmt.Sprintf("%d startups in less than %s", len(e.Startups), CrashWindow)
	}
	return fmt.Sprintf("not ready %d s after installation", int(now.Sub(e.Since).Seconds()))
}

type pingReply struct {
	Version string `json:"version"`
}

// PingVersion: the version of the binary said by the response to the ping
// (the "version" field, semver, from 0.1.40); "" if it does not say it. The
// "connector" field ("1") is the version of the local socket: never read as
// a version of the binary.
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

// Delays of the takeover.
const (
	// LockRetakeTimeout: how long an instance that finds the lock held
	// retries to take it before stopping.
	LockRetakeTimeout = 30 * time.Second
	// WaitShutdownRequested: after the "arreter" signal, the time left to the
	// holder before terminating it.
	WaitShutdownRequested = 15 * time.Second
	// handoverStep: between two tries of the lock.
	handoverStep = 250 * time.Millisecond
)

// HandoverActions: what HandOver does on the machine (cmd/odea, Windows).
type HandoverActions interface {
	// TakeLock: a non-blocking try; true if the lock is taken.
	TakeLock() bool
	// Observed: the holder as it is now (pid read again from the lock; a pid
	// that changes is a new holder).
	Observed() Holder
	// RequestShutdown: the "arreter" signal through the socket.
	RequestShutdown()
	// Finish: terminate THIS pid, if it still holds the lock.
	Finish(pid int) error
	Now() time.Time
	Sleep(time.Duration)
	Journal(string)
}

// Handover: what HandOver produced — the lock taken, or the last decision and
// the last holder seen (for the refusal line).
type Handover struct {
	Taken    bool
	Decision Decision
	Holder   Holder
}

// HandOver: the instance of version `v` could not take the lock. Until
// LockRetakeTimeout, it retries it; between two tries, it decides
// (DecideHandover) about the current holder: stop requested once, terminated
// once (after WaitShutdownRequested if the stop was requested), or nothing.
// The lock is only ever held through TakeLock: never two connectors.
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
