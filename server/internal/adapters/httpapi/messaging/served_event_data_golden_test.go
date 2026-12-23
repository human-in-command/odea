package messaging

import (
	"encoding/json"
	"testing"

	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/domain"
)

// The golden bytes of the event_data a thread page serves, fixed on what the
// untyped maps wrote (#1782): a known event, one this server does not know with
// its nested values, and data no mask touches.
func TestServedEventDataGolden(t *testing.T) {
	masks := []domain.AgentTextMask{{Handle: "a@m", Name: "a", PublicName: "guest"}}
	cases := []struct {
		name, event, stored, want string
		masks                     []domain.AgentTextMask
	}{
		{name: "known", event: "goal", stored: `{"goal":"ask a@m","extra":1}`, masks: masks, want: `{"actor":{"name":"guest"},"goal":"ask guest"}`},
		{name: "unknown nested", event: "later_event",
			stored: `{"b":[{"who":"a@m"},"a@m",2.5,null,true],"a":{"name":"a@m","empty":{},"list":[]},"big":12345678901}`,
			masks:  masks, want: `{"a":{"empty":{},"list":[],"name":"guest"},"b":[{"who":"guest"},"guest",2.5,null,true],"big":12345678901}`},
		{name: "unmasked", event: "later_event", stored: `{"z":"","a":null}`, want: `{"a":null,"z":""}`},
		{name: "no data", event: "later_event", stored: `{}`, masks: masks, want: `null`},
	}
	for _, c := range cases {
		var stored any
		if err := json.Unmarshal([]byte(c.stored), &stored); err != nil {
			t.Fatal(err)
		}
		_, data := httpx.NormalizeSystemEvent(c.event, stored, "line", "a@m")
		got := string(httpx.RawJSONOrNull(sanitizeSystemEventDataWithMasks(data, c.masks)))
		if got != c.want {
			t.Errorf("%s: event data changed:\n got  %s\n want %s", c.name, got, c.want)
		}
	}
}
