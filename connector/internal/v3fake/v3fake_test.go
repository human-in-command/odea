package v3fake

import (
	"fmt"
	"strings"
	"testing"

	"odea/connector/internal/pyjson"
)

// report keeps what the fake would have failed a test with.
type report struct {
	testing.TB
	said []string
}

func (r *report) Helper() {}
func (r *report) Errorf(format string, args ...any) {
	r.said = append(r.said, fmt.Sprintf(format, args...))
}

func TestCallChecksRouteAndReply(t *testing.T) {
	cases := []struct {
		name, method, path string
		reply              any
		said               string
	}{
		{"route with a parameter and a query", "GET", "/api/v3/threads/88?full=1", nil, ""},
		{"unknown route", "GET", "/api/v3/nowhere", nil, "no such route"},
		{"unknown method", "DELETE", "/api/v3/threads", nil, "no such route"},
		{"field the type does not have", "POST", "/api/v3/threads/88/decks/7/blocks",
			pyjson.O("block_number", int64(1)), `unknown field "block_number"`},
		{"typed default answer", "POST", "/api/v3/threads/88/decks/7/blocks", BlockCreated(Block(412, 1)), ""},
		{"field marked unserved", "POST", "/api/v3/threads/88/decks/7/blocks",
			Unserved(pyjson.O("id", int64(1), "panel", int64(2)), "panel"), ""},
		{"off contract reply", "GET", "/api/v3/threads", OffContract(pyjson.O("muted", true)), ""},
		{"off contract reply, unknown route", "GET", "/api/v3/nowhere", OffContract(nil), "no such route"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := &report{TB: t}
			_, err := Call(got, func(string, string, any) (any, error) { return c.reply, nil })(c.method, c.path, nil)
			if c.said == "" {
				if err != nil || len(got.said) != 0 {
					t.Errorf("refused: %v %v", err, got.said)
				}
				return
			}
			if err == nil || len(got.said) != 1 || !strings.Contains(got.said[0], c.said) {
				t.Errorf("want %q, got %v %v", c.said, err, got.said)
			}
		})
	}
}

func TestUnservedReplyReachesTheCodeWhole(t *testing.T) {
	marked := Unserved(pyjson.O("id", int64(1), "panel", int64(2)), "panel")
	got, _ := Reply(t, "POST /api/v3/threads/{}/decks/{}/blocks", marked).(*pyjson.Object)
	if got == nil || !got.Has("panel") {
		t.Errorf("reply: %v", got)
	}
}
