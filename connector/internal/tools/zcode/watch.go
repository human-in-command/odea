package zcode

// ZCode collects its box only during a turn: this watch, started by the session, takes
// over a message pending past --grace seconds (atomic rename to read/: one taker).
// It holds a connection to the service, which shows the session as listening.

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"odea/connector/internal/contract"
	"odea/connector/internal/local"
	"odea/connector/internal/machine"
	"odea/connector/internal/shim"
)

const (
	scanWatch  = 2 * time.Second
	watchGrace = 10.0
)

var zcodeSessRe = regexp.MustCompile(`^sess_[A-Za-z0-9._-]+$`)

type watchOptions struct {
	session, mailboxes string
	grace              float64
	sid                int64
}

// The exact command that restarts THIS watch.
func restartCommand(binary string, o watchOptions) string {
	cmd := []string{binary, "attendre", "--session", o.session}
	if o.sid != 0 {
		cmd = append(cmd, "--odea-session", strconv.FormatInt(o.sid, 10))
	}
	if o.grace != watchGrace {
		cmd = append(cmd, "--grace", strconv.FormatFloat(o.grace, 'g', 6, 64))
	}
	if o.mailboxes != Mailboxes {
		cmd = append(cmd, "--boites", o.mailboxes)
	}
	return joinPath(cmd)
}

func readWatchOptions(argv []string) (watchOptions, string) {
	o := watchOptions{session: os.Getenv("ZCODE_SESSION_ID"), mailboxes: mailboxesRoot(), grace: watchGrace}
	for i := 0; i < len(argv); i++ {
		a := argv[i]
		name, val, with := strings.Cut(a, "=")
		take := func() (string, bool) {
			if with {
				return val, true
			}
			if i+1 < len(argv) {
				i++
				return argv[i], true
			}
			return "", false
		}
		switch name {
		case "--session", "--grace", "--boites", "--odea-session":
			v, ok := take()
			if !ok {
				return o, "argument expected after " + name
			}
			switch name {
			case "--session":
				o.session = v
			case "--boites":
				o.mailboxes = v
			case "--grace":
				f, err := strconv.ParseFloat(v, 64)
				if err != nil {
					return o, "--grace: number expected"
				}
				o.grace = f
			case "--odea-session":
				n, err := strconv.ParseInt(v, 10, 64)
				if err != nil {
					return o, "--odea-session: integer expected"
				}
				o.sid = n
			}
		default:
			return o, "unknown option: " + a
		}
	}
	return o, ""
}

func (z *ZCode) Wait(argv []string, output io.Writer) int {
	for _, a := range argv {
		if a == "-h" || a == "--help" {
			_, _ = fmt.Fprintln(output, "usage: odea attendre --session sess_… [--odea-session N] [--grace 10] [--boites ~/.zcode/mailbox]")
			return 0
		}
	}
	o, err := readWatchOptions(argv)
	if err != "" {
		_, _ = fmt.Fprintf(output, "odea attendre: %s.\n", err)
		return 2
	}
	if !zcodeSessRe.MatchString(o.session) {
		_, _ = fmt.Fprintln(output, "odea attendre: --session sess_… required.")
		return 2
	}
	box := filepath.Join(machine.Expand(o.mailboxes), o.session)
	unread, read := filepath.Join(box, "unread"), filepath.Join(box, "read")
	for _, d := range []string{unread, read} {
		_ = os.MkdirAll(d, 0o700)
	}
	binary, e := os.Executable()
	if e != nil {
		binary = "odea"
	}
	restart := restartCommand(binary, o)
	restartLine := "restart it in the background (run_in_background: true):\n  " + restart
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, syscall.SIGTERM, syscall.SIGHUP, os.Interrupt)
	go func() {
		s := <-shutdown
		name := map[os.Signal]string{syscall.SIGTERM: "SIGTERM", syscall.SIGHUP: "SIGHUP", os.Interrupt: "SIGINT"}[s]
		_, _ = fmt.Fprintf(output, "odea attendre: watch stopped by signal (%s) — you are no longer reachable while idle: %s\n", name, restartLine)
		os.Exit(0)
	}()
	m := z.machine
	v, errV := m.Lock(filepath.Join(box, ".attendre.lock"))
	if errV != nil {
		_, _ = fmt.Fprintf(output, "odea attendre: lock failed (%v) — %s\n", errV, restartLine)
		return 2
	}
	if v == nil {
		_, _ = fmt.Fprintln(output, "odea attendre: a watch is already running for this session — nothing to do.")
		return 0
	}
	defer v.Release()
	go plug(z.machine, o)
	seenSet := map[string]time.Time{}
	for {
		now := time.Now()
		names := jsonOf(unread)
		nv := map[string]time.Time{}
		ready := false
		for _, n := range names {
			t, ok := seenSet[n]
			if !ok {
				t = now
			}
			nv[n] = t
			if now.Sub(t).Seconds() >= o.grace {
				ready = true
			}
		}
		seenSet = nv
		if ready {
			var taken []*watchEnvelope
			for _, n := range names {
				src := filepath.Join(unread, n)
				d := readEnvelope(src)
				if os.Rename(src, filepath.Join(read, n)) != nil {
					continue
				}
				if d != nil {
					taken = append(taken, d)
				}
			}
			if len(taken) > 0 {
				_, _ = fmt.Fprintf(output, "Odea — %d message(s) received while the session was idle:\n\n", len(taken))
				for _, d := range taken {
					_, _ = fmt.Fprintln(output, strings.TrimRightFunc(d.Content, isPySpace))
					fmt.Fprintln(output)
				}
				fmt.Fprintf(output, "Reply in the relevant thread, then RESTART this watch in the background "+
					"(Bash tool, run_in_background: true) to stay reachable:\n  %s\n", restart)
				return 0
			}
			seenSet = map[string]time.Time{}
		}
		time.Sleep(scanWatch)
	}
}

func jsonOf(d string) []string {
	e, err := os.ReadDir(d)
	if err != nil {
		return nil
	}
	var out []string
	for _, x := range e {
		if filepath.Ext(x.Name()) == ".json" {
			out = append(out, x.Name())
		}
	}
	sort.Strings(out)
	return out
}

type watchEnvelope struct {
	Content string `json:"content"`
}

func isPySpace(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) }

func readEnvelope(p string) *watchEnvelope {
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var d watchEnvelope
	if json.Unmarshal(b, &d) != nil {
		return nil
	}
	return &d
}

type signalWaitSignal struct {
	Key       string `json:"key"`
	Tool      string `json:"tool"`
	SessionID int64  `json:"session_id,omitempty"`
}

type signalWaitRequest struct {
	V       int              `json:"v"`
	Command string           `json:"command"`
	Signal  signalWaitSignal `json:"signal"`
}

// Holds the connection to the service and reconnects if it restarts; silent, since its
// output is all the session sees at its end.
func plug(m contract.Machine, o watchOptions) {
	req := signalWaitRequest{
		V:       shim.Protocol(),
		Command: contract.SignalWait,
		Signal: signalWaitSignal{
			Key:       o.session,
			Tool:      "zcode",
			SessionID: o.sid,
		},
	}
	for {
		conn, err := local.Hold(m, shim.LocalAddress(m), req)
		if err != nil {
			time.Sleep(5 * time.Second)
			continue
		}
		_, err = local.ReadResponse(m, conn, 1<<20)
		conn.Close()
		if err == nil {
			time.Sleep(30 * time.Second)
		} else {
			time.Sleep(2 * time.Second)
		}
	}
}
