// Package local is the client of the service socket. The wire protocol matches the original Python client: an AF_UNIX socket,
// the multiprocessing.connection framing (length on 4 big-endian signed bytes, then the body; -1 then 8 bytes beyond 2 GiB), a UTF-8 JSON body, no handshake: the service recognizes the peer by SO_PEERCRED.
package local

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"syscall"
	"time"
	"unicode/utf8"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
	"odea/connector/internal/state"
)

// Platform is the Python's `sys.platform`, for identical messages.
func Platform() string { return machine.Platform() }

// Reason kept free of secrets, in the same words as the Python client (ConnecteurInjoignable).
type Unreachable struct{ Reason string }

func (e *Unreachable) Error() string { return e.Reason }

type Limits struct {
	MaxReply int
	Timeout  time.Duration
}

func pyErrorName(m contract.Machine, err error) string {
	var errno syscall.Errno
	if errors.As(err, &errno) {
		if n := m.SystemErrorName(uintptr(errno)); n != "" {
			return n
		}
		switch errno {
		case syscall.ECONNREFUSED:
			return "ConnectionRefusedError"
		case syscall.ENOENT:
			return "FileNotFoundError"
		case syscall.EACCES, syscall.EPERM:
			return "PermissionError"
		case syscall.ECONNRESET:
			return "ConnectionResetError"
		case syscall.EPIPE:
			return "BrokenPipeError"
		case syscall.ETIMEDOUT:
			return "TimeoutError"
		}
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "EOFError"
	}
	return "OSError"
}

// Errors are always *Unreachable; m names a system error the way Python does (SystemErrorName).
func Send(m contract.Machine, address string, query any, lim Limits) (*Response, error) {
	if address == "" {
		return nil, &Unreachable{"local socket not supported under " + Platform()}
	}
	if _, err := os.Stat(address); err != nil {
		return nil, &Unreachable{"no socket " + address}
	}
	dialTimeout := 10 * time.Second
	if lim.Timeout > 0 && lim.Timeout < dialTimeout {
		dialTimeout = lim.Timeout
	}
	conn, err := net.DialTimeout("unix", address, dialTimeout)
	if err != nil {
		return nil, &Unreachable{pyErrorName(m, err) + " on " + address}
	}
	defer conn.Close()
	body, err := encode(query)
	if err != nil {
		return nil, &Unreachable{"exchange interrupted (TypeError)"}
	}
	if err := writeFrame(conn, body); err != nil {
		return nil, &Unreachable{"exchange interrupted (" + pyErrorName(m, err) + ")"}
	}
	_ = conn.SetReadDeadline(time.Now().Add(lim.Timeout))
	raw, err := readFrame(conn, lim.MaxReply, func() { _ = conn.SetReadDeadline(time.Time{}) })
	if err != nil {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return nil, &Unreachable{fmt.Sprintf("no answer in %.0f s", lim.Timeout.Seconds())}
		}
		var ec *frameError
		if errors.As(err, &ec) {
			return nil, &Unreachable{"exchange interrupted (" + ec.name + ")"}
		}
		return nil, &Unreachable{"exchange interrupted (" + pyErrorName(m, err) + ")"}
	}
	return decodeResponse(raw)
}

func decodeResponse(raw []byte) (*Response, error) {
	if !validUTF8(raw) {
		return nil, &Unreachable{"exchange interrupted (UnicodeDecodeError)"}
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var msg json.RawMessage
	if err := d.Decode(&msg); err != nil || d.More() {
		return nil, &Unreachable{"exchange interrupted (JSONDecodeError)"}
	}
	trimmed := bytes.TrimSpace(msg)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return nil, &Unreachable{"unreadable answer of the connector"}
	}
	translated, err := fromOlderResponseBytes(trimmed)
	if err != nil {
		return nil, &Unreachable{"unreadable answer of the connector"}
	}
	var r Response
	if err := r.UnmarshalJSON(translated); err != nil || r.fields == nil {
		return nil, &Unreachable{"unreadable answer of the connector"}
	}
	outputRaw, ok := r.Field("output")
	if !ok {
		return nil, &Unreachable{"unreadable answer of the connector"}
	}
	var outStr string
	if !unmarshalJSONString(outputRaw, &outStr) {
		return nil, &Unreachable{"unreadable answer of the connector"}
	}
	return &r, nil
}

// encode: UTF-8 JSON, without HTML escaping (the Python:
// ensure_ascii=False).
func encode(v any) ([]byte, error) {
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

func writeFrame(w io.Writer, body []byte) error {
	var head []byte
	if len(body) > 0x7fffffff {
		head = make([]byte, 12)
		binary.BigEndian.PutUint32(head, 0xffffffff)
		binary.BigEndian.PutUint64(head[4:], uint64(len(body)))
	} else {
		head = make([]byte, 4)
		binary.BigEndian.PutUint32(head, uint32(len(body)))
	}
	_, err := w.Write(append(head, body...))
	return err
}

type frameError struct{ name string }

func (e *frameError) Error() string { return e.name }

// Mirrors Connection.recv_bytes: afterHead runs once the length is read, because the Python waits for the answer with poll and then reads the body without a timeout.
func readFrame(r io.Reader, max int, afterHead func()) ([]byte, error) {
	head := make([]byte, 4)
	if err := readAll(r, head); err != nil {
		return nil, err
	}
	size := int64(int32(binary.BigEndian.Uint32(head)))
	if size == -1 {
		large := make([]byte, 8)
		if err := readAll(r, large); err != nil {
			return nil, err
		}
		size = int64(binary.BigEndian.Uint64(large))
	}
	if afterHead != nil {
		afterHead()
	}
	if size < 0 || (max > 0 && size > int64(max)) {
		return nil, &frameError{"OSError"}
	}
	body := make([]byte, size)
	if err := readAll(r, body); err != nil {
		return nil, err
	}
	return body, nil
}

// Same errors as Python's _recv: nothing read at all is EOFError; a cut in the middle is OSError (`got end of file during message`).
func readAll(r io.Reader, b []byte) error {
	n, err := io.ReadFull(r, b)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, io.EOF) && n == 0:
		return &frameError{"EOFError"}
	case errors.Is(err, io.ErrUnexpectedEOF):
		return &frameError{"OSError"}
	}
	return err
}

func validUTF8(b []byte) bool { return utf8.Valid(b) }

func PyErrorName(m contract.Machine, err error) string { return pyErrorName(m, err) }

// The service answers a held request only to refuse it; otherwise the connection stays silent until one side closes it.
func Hold(m contract.Machine, address string, query any) (net.Conn, error) {
	if address == "" {
		return nil, &Unreachable{"local socket not supported under " + Platform()}
	}
	if _, err := os.Stat(address); err != nil {
		return nil, &Unreachable{"no socket " + address}
	}
	conn, err := net.DialTimeout("unix", address, 10*time.Second)
	if err != nil {
		return nil, &Unreachable{pyErrorName(m, err) + " on " + address}
	}
	body, err := encode(query)
	if err == nil {
		err = writeFrame(conn, body)
	}
	if err != nil {
		conn.Close()
		return nil, &Unreachable{"exchange interrupted (" + pyErrorName(m, err) + ")"}
	}
	return conn, nil
}

func ReadResponse(m contract.Machine, conn net.Conn, max int) (*Response, error) {
	raw, err := readFrame(conn, max, nil)
	if err != nil {
		var ec *frameError
		if errors.As(err, &ec) {
			return nil, &Unreachable{"exchange interrupted (" + ec.name + ")"}
		}
		return nil, &Unreachable{"exchange interrupted (" + pyErrorName(m, err) + ")"}
	}
	return decodeResponse(raw)
}

func ServiceAddress(m contract.Machine, home string) string { return state.For(home, m.Name()).Socket }

// ODEA_SOCKET (read by the caller through config.Read, never here) wins over the Go service's socket.
// The caller's HOME is read by the caller itself: a documented exception.
func CommandAddress(m contract.Machine, socket, home string) string {
	if socket != "" {
		return socket
	}
	if home == "" || !m.ReliableHomeVariable() { // Windows: %USERPROFILE%, never a Git Bash HOME
		home, _ = os.UserHomeDir()
	}
	return ServiceAddress(m, home)
}

func Exists(p string) bool { _, err := os.Stat(p); return err == nil }
