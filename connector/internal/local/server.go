package local

// The server of the local socket (formerly `agora_local.ServeurLocal`,
// ported as is): a Unix socket (folder 0700, socket 0600), the peer's uid
// checked (SO_PEERCRED), at most Concurrency commands served at once, one
// thread (goroutine) per command. The handling of a request is injected
// (`Handler`): the operations live in their package.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/pyjson"
)

// Server settings (agora_local.py).
const (
	Concurrency  = 8
	RequestWaitS = 10 * time.Second
)

// Handler: a decoded request (nil if unreadable), the peer's pid (aPID
// false: unknown) → the response `{v, code, output, notes, …}`. Does not
// panic.
type Handler func(req any, pid int, aPID bool) *pyjson.Object

// LongCommand: a request that holds its connection (the `attendre` watch): it is
// served outside the Concurrency limit, and returns the response to write
// (nil: nothing, the connection is closed). `c`: the connection, to know
// when the caller leaves.
type LongCommand func(req map[string]any, pid int, aPID bool, c net.Conn) *pyjson.Object

// RawHandler handles a raw JSON request (nil if unreadable) and peer PID,
// returning the encoded JSON response bytes. Does not panic.
type RawHandler func(raw []byte, pid int, aPID bool) []byte

// RawLongCommand handles a raw JSON request that holds its connection outside
// the Concurrency limit, returning the encoded JSON response bytes (nil: nothing).
type RawLongCommand func(raw []byte, pid int, aPID bool, c net.Conn) []byte

// Server: the connector's local socket.
type Server struct {
	Address    string
	Machine    contract.Machine
	Handle     Handler
	RawHandle  RawHandler
	Journal    func(string)
	MaxRequest int
	Protocol   int
	// LongSlots: by command name, the requests that hold their connection.
	LongSlots    map[string]LongCommand
	RawLongSlots map[string]RawLongCommand

	listener net.Listener
	places   chan struct{}
	mu       sync.Mutex
}

// PrepareDir follows `preparer_dossier`: the socket's folder, created
// as 0700 if missing; refused if it belongs to another user, or is open and
// cannot be fixed. "": ready.
func PrepareDir(address string, m contract.Machine) string {
	d := filepath.Dir(address)
	if err := os.MkdirAll(d, 0o700); err != nil {
		return fmt.Sprintf("cannot create directory %s (%s)", d, pyErrorName(m, err))
	}
	st, err := os.Stat(d)
	if err != nil {
		return fmt.Sprintf("cannot access directory %s (%s)", d, pyErrorName(m, err))
	}
	if ownerOf(st) != os.Getuid() {
		return "directory " + d + " is owned by another user"
	}
	if m.ACLProtection() {
		// No POSIX permissions: the "user only" ACL.
		if machine.ProtectedFolder(d) != "" {
			if err := machine.ProtectDir(d); err != nil {
				return "directory " + d + ": cannot set user-only ACL (" + err.Error() + ")"
			}
		}
		return ""
	}
	if st.Mode().Perm()&0o077 != 0 {
		if err := os.Chmod(d, 0o700); err != nil {
			return "directory " + d + " is accessible to group or others and cannot be fixed"
		}
	}
	return ""
}

// Start: prepares the folder, removes a socket left by a stopped
// connector, listens, sets 0600, and serves in a goroutine.
func (s *Server) Start() error {
	if s.Address == "" {
		return errors.New("local socket not supported on " + Platform())
	}
	if p := PrepareDir(s.Address, s.Machine); p != "" {
		return errors.New(p)
	}
	if st, err := os.Lstat(s.Address); err == nil && st.Mode()&fs.ModeSocket != 0 {
		_ = os.Remove(s.Address)
	}
	l, err := s.Machine.ListenLocal(s.Address)
	if err != nil {
		return err
	}
	if !s.Machine.ACLProtection() { // on Windows, the ACL inherited from the folder
		if err := os.Chmod(s.Address, 0o600); err != nil {
			l.Close()
			return err
		}
	}
	s.listener = l
	s.places = make(chan struct{}, Concurrency)
	go s.loop()
	s.journal(fmt.Sprintf("local socket: %s (odea command, protocol %d)", s.Address, s.Protocol))
	return nil
}

// Stop: closes the listener.
func (s *Server) Stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.listener != nil {
		_ = s.listener.Close()
		s.listener = nil
	}
}

func (s *Server) journal(m string) {
	if s.Journal != nil {
		s.Journal(m)
	}
}

func (s *Server) loop() {
	for {
		s.mu.Lock()
		l := s.listener
		s.mu.Unlock()
		if l == nil {
			return
		}
		c, err := l.Accept()
		if err != nil {
			s.mu.Lock()
			done := s.listener == nil
			s.mu.Unlock()
			if done {
				return
			}
			time.Sleep(200 * time.Millisecond)
			continue
		}
		select {
		case s.places <- struct{}{}:
			go s.serve(c)
		default:
			go s.busy(c)
		}
	}
}

type busyReply struct {
	V            int      `json:"v"`
	Code         int      `json:"code"`
	Notes        []string `json:"notes"`
	Output       string   `json:"output"`
	LegacyOutput string   `json:"sortie"`
}

func (s *Server) busy(c net.Conn) {
	defer c.Close()
	msg := fmt.Sprintf("refusal busy: %d commands in progress → retry in a few seconds", Concurrency)
	b, err := encode(busyReply{V: s.Protocol, Code: 1, Notes: []string{}, Output: msg, LegacyOutput: msg})
	if err == nil {
		_ = writeFrame(c, b)
	}
}

type requestHeader struct {
	V       json.RawMessage `json:"v"`
	Command string          `json:"command"`
}

func decodeRequestValue(raw []byte) any {
	var req any
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if d.Decode(&req) != nil || d.More() {
		return nil
	}
	return req
}

func (s *Server) serve(c net.Conn) {
	place := true
	defer func() {
		c.Close()
		if place {
			<-s.places
		}
	}()
	pid, uid, err := s.Machine.Peer(c)
	aPID := err == nil && pid > 0
	if err == nil && uid != os.Getuid() {
		s.journal(fmt.Sprintf("local socket: peer from another user (uid %d), refused", uid))
		return
	}
	_ = c.SetReadDeadline(time.Now().Add(RequestWaitS))
	raw, err := readFrame(c, s.MaxRequest, func() { _ = c.SetReadDeadline(time.Time{}) })
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return // `conn.poll(ATTENTE_REQUETE_S)` false: nothing
		}
		var ec *frameError
		name := pyErrorName(s.Machine, err)
		if errors.As(err, &ec) {
			name = ec.name
		}
		s.journal("local socket: exchange interrupted (" + name + ")")
		return
	}
	if !aPID {
		pid = 0
	}
	valid := validUTF8(raw) && decodeRequestValue(raw) != nil
	older := false
	if valid {
		raw, older = newerRequestBytes(raw, s.Protocol)
	}
	answer := func(rep []byte) error {
		if older {
			rep = toOlderResponseBytes(rep)
		}
		return writeFrame(c, rep)
	}
	if valid {
		var hdr requestHeader
		if json.Unmarshal(raw, &hdr) == nil {
			if v, ok := jsonInt64Value(hdr.V); ok && v == int64(s.Protocol) {
				if f, ok := s.RawLongSlots[hdr.Command]; ok {
					place = false
					<-s.places
					_ = c.SetReadDeadline(time.Time{})
					if rep := f(raw, pid, aPID, c); rep != nil {
						_ = answer(rep)
					}
					return
				}
				if f, ok := s.LongSlots[hdr.Command]; ok {
					if m, ok := decodeRequestValue(raw).(map[string]any); ok {
						// Outside the limit: a watch holds its connection for hours.
						place = false
						<-s.places
						_ = c.SetReadDeadline(time.Time{})
						if rep := f(m, pid, aPID, c); rep != nil {
							if b, err := json.Marshal(rep); err == nil {
								_ = answer(b)
							}
						}
						return
					}
				}
			}
		}
	}
	var repBytes []byte
	if s.RawHandle != nil {
		var reqBytes []byte
		if valid {
			reqBytes = raw
		}
		repBytes = s.RawHandle(reqBytes, pid, aPID)
	} else {
		var req any
		if valid {
			req = decodeRequestValue(raw)
		}
		b, err := json.Marshal(s.Handle(req, pid, aPID))
		if err != nil {
			s.journal("local socket: exchange interrupted (" + pyErrorName(s.Machine, err) + ")")
			return
		}
		repBytes = b
	}
	if err := answer(repBytes); err != nil {
		s.journal("local socket: exchange interrupted (" + pyErrorName(s.Machine, err) + ")")
	}
}

// StripPy follows `str.strip()`.
func StripPy(s string) string { return stripPy(s) }

// stripPy follows `str.strip()`.
func stripPy(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) })
}
