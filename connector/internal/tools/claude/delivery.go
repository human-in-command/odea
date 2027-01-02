package claude

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf16"

	"odea/connector/internal/contract"
	"odea/connector/internal/local"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
)

func attestable(m string) bool { return m == "bypass" || m == "prompting" }

func pySpace(r rune) bool {
	return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f)
}

// A `<` that would open an envelope tag in the body becomes `<\\`.
func escapeEnvelope(text string) string {
	var b strings.Builder
	for i := 0; i < len(text); i++ {
		c := text[i]
		b.WriteByte(c)
		if c != '<' {
			continue
		}
		rest := text[i+1:]
		if strings.HasPrefix(rest, `\`) {
			continue
		}
		r := strings.TrimPrefix(rest, "/")
		r = strings.TrimLeftFunc(r, pySpace)
		if len(r) >= len(Envelope) && strings.EqualFold(r[:len(Envelope)], Envelope) {
			b.WriteString(`\\`)
		}
	}
	return b.String()
}

func Wrap(text, mode string) string {
	return `<` + Envelope + ` from="odea-connector" from-name="odea-connector" from-mode="` + mode +
		`">` + "\n" + escapeEnvelope(text) + "\n</" + Envelope + ">"
}

func dumpsASCIIString(s string) string {
	var b strings.Builder
	b.Grow(len(s) + 2)
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 || r >= 0x7f {
				if r <= 0xffff {
					fmt.Fprintf(&b, `\u%04x`, r)
				} else {
					r1, r2 := utf16.EncodeRune(r)
					fmt.Fprintf(&b, `\u%04x\u%04x`, r1, r2)
				}
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

// Encoded as Python's `json.dumps` writes it (ASCII).
func DeliveryLines(text, token, mode string) []byte {
	if mode != "" {
		text = Wrap(text, mode)
	}
	var b strings.Builder
	if token != "" {
		b.WriteString(`{"type": "auth", "token": ` + dumpsASCIIString(token) + "}\n")
	}
	b.WriteString(`{"type": "user", "message": {"role": "user", "content": ` + dumpsASCIIString(text) + "}}\n")
	return []byte(b.String())
}

// Box key Claude Code publishes for its peers (2.1.286 binary): `<pid>.<sha256(socket path)>.key`.
func PeerKeyFile(root string, pid int, socket string) string {
	abs, err := filepath.Abs(socket)
	if err != nil {
		abs = socket
	}
	h := sha256.Sum256([]byte(abs))
	return filepath.Join(root, "sessions", fmt.Sprintf("%d.%s.key", pid, hex.EncodeToString(h[:])))
}

func ReadPeerKey(path string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var v struct {
		PeerToken string `json:"peerToken"`
	}
	if json.Unmarshal(b, &v) != nil || len(v.PeerToken) != 32 {
		return ""
	}
	for _, c := range v.PeerToken {
		if !strings.ContainsRune("0123456789abcdef", c) {
			return ""
		}
	}
	return v.PeerToken
}

type claudeDelivery struct {
	tool        *Claude
	key         string
	mu          sync.Mutex
	sid         int64
	socket      string
	token       string
	pid         int
	start       string
	mode        string
	lock        contract.Lock
	lockPath    string
	stop        chan struct{}
	stopped     bool
	directs     []string
	expectedSet map[string]string
	onEntry     func()
}

func (l *claudeDelivery) startOf(pid int) string {
	d, err := l.tool.machine.ProcessStart(pid)
	if err != nil {
		return ""
	}
	return d
}

// Without a token from the hook shim, the peer key is re-read on each drop: a
// session resumed without one stays deliverable.
func (l *claudeDelivery) effectiveToken() string {
	if l.token != "" || l.pid <= 0 {
		return l.token
	}
	return ReadPeerKey(PeerKeyFile(l.tool.root, l.pid, l.socket))
}

func (l *claudeDelivery) Deliver(text string, msg *contract.DeliveryMessage) error {
	var ident string
	if msg != nil {
		ident = msg.ID
	}
	err := l.writeToChannel(text)
	if err == nil {
		l.noteDelivered(ident, true)
		return nil
	}
	// A refused attestation or an unconfirmed delivery is not a dead channel: no resume turn would take
	// the message. The failure propagates as is; the cursor has not moved, so the message is retried.
	var ec *confirmationError
	if errors.Is(err, errUnknownMode) || errors.As(err, &ec) {
		return err
	}
	// Known to the table (dead but wakeable): the message waits for the resume turn on the machine, and the
	// acknowledgement goes out. Outside the table the failure propagates as before.
	taken, derr := l.tool.depositPending(l.key, text, ident)
	if !taken {
		name := socketErrorName(l.tool.machine, err)
		if isSocketGone(l.socket, name, err) {
			// The socket is gone when the session ended in transit (Claude Code removes it at exit): not a delivery failure.
			return contract.NewSessionEndedRefusal(fmt.Sprintf("session ended: socket %s gone", l.path()))
		}
		return contract.NewFailure("socket %s : %s", l.path(), name)
	}
	if derr != nil {
		return contract.NewFailure("waiting for resume: %s", ErrorName(derr))
	}
	l.noteDelivered(ident, false)
	return nil
}

type channel interface {
	io.ReadWriteCloser
	SetDeadline(time.Time) error
	SetReadDeadline(time.Time) error
}

func socketErrorName(m contract.Machine, err error) string {
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return "TimeoutError"
	}
	return local.PyErrorName(m, err)
}

// On Windows, dialing a missing AF_UNIX socket returns WSAECONNREFUSED instead of ENOENT;
// statting non-pipe paths distinguishes a vanished socket from a refused live one (#3618).
func isSocketGone(path, errorName string, err error) bool {
	if errors.Is(err, fs.ErrNotExist) || errorName == "FileNotFoundError" {
		return true
	}
	if path == "" || strings.HasPrefix(strings.ToLower(strings.ReplaceAll(path, "/", `\`)), `\\.\pipe\`) {
		return false
	}
	_, statErr := os.Stat(path)
	return errors.Is(statErr, fs.ErrNotExist)
}

func (l *claudeDelivery) Pulse() (bool, string, bool) {
	l.mu.Lock()
	path, pid, start := l.socket, l.pid, l.start
	l.mu.Unlock()
	// Mirror of zcodeDelivery.Pulse.
	r := l.tool.launchedByKey(l.key)
	dead := func(why string) (bool, string, bool) {
		if r != nil {
			l.tool.lmu.Lock()
			end := r.Terminated
			l.tool.lmu.Unlock()
			if end {
				return false, "conversation " + l.key + " ended by Odea", true
			}
			// Wakeable is not woken — messages that wait without a wake-up report the outage
			// (outage.go).
			if reason, outage := l.tool.wakeInOutage(l.key, time.Now()); outage {
				l.tool.journal("%s", reason)
				return false, reason, false
			}
			// Wakeable, but not while Claude is logged out on the machine (the polling says so).
			if reason := l.tool.logout(); reason != "" {
				return true, "conversation " + l.key + " dead: " + reason +
					"; woken by claude --resume when connection returns", false
			}
			return true, "conversation " + l.key + " stopped: woken by claude --resume on incoming message", false
		}
		if l.tool.endDecided(l.key) {
			return false, "conversation " + l.key + " ended by Odea", true
		}
		return false, why, false
	}
	ok, err := isChannel(path)
	if err != nil {
		return dead("socket de session disparue (" + path + ")")
	}
	if !ok {
		return dead(path + " is no longer a socket")
	}
	if pid > 0 {
		d, err := l.tool.machine.ProcessStart(pid)
		if err != nil {
			return true, "alive", false
		}
		if d == "" {
			return dead(fmt.Sprintf("session process %d dead", pid))
		}
		if start != "" && d != start {
			return dead(fmt.Sprintf("PID %d reused: session dead", pid))
		}
	}
	return true, "vivant", false
}

func (l *claudeDelivery) Refresh(sig contract.Signal) {
	// The same key under a new Odea session (a resume declared before the former delivery closed): not a
	// signal from the served session.
	l.mu.Lock()
	fresh := sig.WithSessionID && sig.SessionID != 0 && sig.SessionID != l.sid
	pid := l.pid
	l.mu.Unlock()
	if sig.WithPID && sig.PID > 0 {
		pid = sig.PID
	}
	if fresh {
		l.tool.reopenIfResumed(l.key, pid)
	}
	l.tool.linkUp(l.key, sig)
	// A signal silent about the mode does not unlearn an attestation (attestation.go).
	mode := sig.Mode
	if !attestable(mode) {
		mode = l.tool.knownMode(l.key)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if sig.Token != "" {
		l.token = sig.Token
	}
	l.mode = mode
	if sig.Socket != "" {
		l.socket = sig.Socket
	}
	if sig.WithPID && sig.PID > 0 && sig.PID != l.pid {
		l.pid = sig.PID
		l.start = l.startOf(sig.PID)
	}
	if sig.WithSessionID {
		l.sid = sig.SessionID
	}
}

// The attested mode stays in the envelope (`from-mode`): Claude Code's protocol.
func (l *claudeDelivery) Detail() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.tool.WokenByConnector(l.key) {
		return "by the machine connector; stopped, woken by claude --resume"
	}
	return "by the machine connector"
}

func (l *claudeDelivery) SessionID() int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.sid
}

func (l *claudeDelivery) Close() error {
	l.mu.Lock()
	l.onEntry = nil
	if !l.stopped {
		l.stopped = true
		close(l.stop)
	}
	v := l.lock
	l.lock = nil
	l.mu.Unlock()
	if v != nil {
		_ = v.Release()
	}
	l.tool.deliveries.Forget(l.key, l)
	return nil
}

// The delivery lock, `v2_<identity>.lock`: never two deliverers for one session.
func HandoffIdentity(name, repo, key string) string { return state.Safe(name + "|" + repo + "|" + key) }

var heldLock = machine.LockHeld

// A dead but wakeable conversation opens without a live channel: its messages wait for the resume
// turn (e.g. after a machine restart).
func (c *Claude) OpenDelivery(s *contract.LocalSession, sig contract.Signal) (contract.Delivery, error) {
	if s.Version != "" && VersionBelow(s.Version, MessagingVersion) {
		return nil, contract.NewRefusal("version %s on %s (no messaging)", s.Version, MessagingVersion)
	}
	path := sig.Socket
	if path == "" {
		path = s.Socket
	}
	wakeable := c.WokenByConnector(s.Key)
	if path == "" && !wakeable {
		return nil, contract.NewRefusal("unknown messaging socket (neither shim nor registry provided it)")
	}
	if path != "" {
		ok, err := isChannel(path)
		if (err != nil || !ok) && !wakeable {
			if err != nil {
				return nil, contract.NewRefusal("session messaging socket disappeared")
			}
			return nil, contract.NewRefusal("session messaging socket is not a socket")
		}
	}
	name, repo := sig.Name, sig.Repository
	if name == "" || repo == "" || s.Key == "" {
		return nil, contract.NewRefusal("missing name, project, or session key: cannot compute relay lock")
	}
	mode := sig.Mode
	if !attestable(mode) {
		// The hook shim sees no mode (no permission_mode in its input, no CLI in its ancestry) for a `--bg`
		// session born from a daemon spare: the connector attests from what it knows.
		mode = c.knownMode(s.Key)
	}
	clean := filepath.Join(c.stateDir, "v2_"+HandoffIdentity(name, repo, s.Key)+".lock")
	others, _ := filepath.Glob(filepath.Join(escapedGlob(c.stateDir, c.machine.Name()), "v2_*_"+escapedGlob(state.Safe(s.Key), c.machine.Name())+".lock"))
	for _, f := range others {
		if f != clean && heldLock(f) {
			return nil, contract.NewAlreadyDeliveredRefusal(fmt.Sprintf("another deliverer already holds this session (lock %s)", filepath.Base(f)))
		}
	}
	v, err := c.machine.Lock(clean)
	if err != nil {
		return nil, contract.NewRefusal("delivery lock failed: %v", err)
	}
	if v == nil {
		return nil, contract.NewAlreadyDeliveredRefusal(fmt.Sprintf("another deliverer already holds this session (lock %s)", filepath.Base(clean)))
	}
	pid := s.PID
	if sig.WithPID {
		pid = sig.PID
	}
	sid := int64(0)
	if sig.WithSessionID {
		sid = sig.SessionID
	}
	token := sig.Token
	liv := &claudeDelivery{tool: c, key: s.Key, sid: sid, socket: path, token: token, pid: pid, mode: mode,
		lock: v, lockPath: clean, stop: make(chan struct{})}
	if s.WithSessionID && sid == 0 {
		liv.sid = s.SessionID
	}
	if pid > 0 {
		liv.start = liv.startOf(pid)
	}
	// A live resume of a conversation ended by Odea makes it wakeable again.
	c.reopenIfResumed(s.Key, pid)
	go liv.watchOver()
	return c.deliveries.Keep(s.Key, liv), nil
}
