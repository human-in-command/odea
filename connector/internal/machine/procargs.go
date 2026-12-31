package machine

import (
	"bytes"
	"encoding/binary"
	"errors"
	"strings"
)

// parseProcArgs reads macOS `kern.procargs2`: argc (int32), the executable's
// path, NUL padding, then argc NUL-terminated arguments and the environment.
func parseProcArgs(raw []byte) ([]string, error) {
	unreadable := errors.New("unreadable process arguments")
	if len(raw) < 4 {
		return nil, unreadable
	}
	count := int(int32(binary.LittleEndian.Uint32(raw)))
	_, rest, found := bytes.Cut(raw[4:], []byte{0})
	if !found || count < 0 {
		return nil, unreadable
	}
	rest = bytes.TrimLeft(rest, "\x00")
	var out []string
	for ; count > 0; count-- {
		argument, after, ended := bytes.Cut(rest, []byte{0})
		if !ended {
			return nil, unreadable
		}
		if len(argument) > 0 {
			out = append(out, strings.ToValidUTF8(string(argument), "\uFFFD"))
		}
		rest = after
	}
	return out, nil
}
