package connector

import (
	"encoding/json"
	"strings"
	"testing"

	"odea/connector/internal/config"
	"odea/connector/internal/machine"
	"odea/shared/apiv3"
)

func TestDeclarationBodyLinger(t *testing.T) {
	newConn := func(read func() apiv3.LingerState) *Connector {
		return &Connector{
			Conf:       &config.MachineConfig{},
			Machine:    machine.LocalePath(),
			Journal:    func(string) {},
			LingerRead: read,
		}
	}

	t.Run("absent when reader unset", func(t *testing.T) {
		conn := newConn(nil)
		raw, err := json.Marshal(conn.DeclarationBody())
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), `"linger"`) {
			t.Fatalf("expected linger omitted, got %s", raw)
		}
	})

	for _, want := range apiv3.AllLingerStates() {
		t.Run(string(want), func(t *testing.T) {
			conn := newConn(func() apiv3.LingerState { return want })
			body := conn.DeclarationBody()
			if body.Linger != want {
				t.Fatalf("body.Linger = %q, want %q", body.Linger, want)
			}
		})
	}

	t.Run("absent when unreadable", func(t *testing.T) {
		conn := newConn(func() apiv3.LingerState { return "" })
		raw, err := json.Marshal(conn.DeclarationBody())
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), `"linger"`) {
			t.Fatalf("expected linger omitted when unreadable, got %s", raw)
		}
	})
}
