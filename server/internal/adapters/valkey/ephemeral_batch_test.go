package valkey

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"reflect"
	"strconv"
	"testing"
	"time"

	vk "github.com/valkey-io/valkey-go"

	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

type recordingValkeyClient struct {
	vk.Client
	builder      vk.Builder
	doCalls      int
	doMultiCalls int
	lastCommands [][]string
	errAt        int
	errToReturn  error
}

func newOfflineBuilder(t *testing.T) vk.Builder {
	t.Helper()
	client, _ := vk.NewClient(vk.ClientOption{
		InitAddress:       []string{"127.0.0.1:0"},
		ForceSingleClient: true,
		DisableCache:      true,
		DisableRetry:      true,
		DialCtxFn: func(context.Context, string, *net.Dialer, *tls.Config) (net.Conn, error) {
			return nil, errors.New("offline")
		},
	})
	if client == nil {
		t.Fatal("expected non-nil single client for command builder")
	}
	builder := client.B()
	client.Close()
	return builder
}

func (c *recordingValkeyClient) B() vk.Builder {
	return c.builder
}

func (c *recordingValkeyClient) Nodes() map[string]vk.Client {
	return map[string]vk.Client{"mock": c}
}

func (c *recordingValkeyClient) Do(_ context.Context, _ vk.Completed) vk.ValkeyResult {
	c.doCalls++
	return vk.NewResult(vk.ValkeyMessage{}, nil)
}

func (c *recordingValkeyClient) DoMulti(_ context.Context, multi ...vk.Completed) []vk.ValkeyResult {
	c.doMultiCalls++
	c.lastCommands = make([][]string, len(multi))
	resps := make([]vk.ValkeyResult, len(multi))
	for i, cmd := range multi {
		c.lastCommands[i] = append([]string(nil), cmd.Commands()...)
		if c.errToReturn != nil && i == c.errAt {
			resps[i] = vk.NewErrorResult(c.errToReturn)
			continue
		}
		resps[i] = vk.NewResult(vk.ValkeyMessage{}, nil)
	}
	return resps
}

func TestUpsertPresencesBatchPipelinedAndMatchesSingleEncoding(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	busyAt := now.Add(-15 * time.Second)
	inTurn := true

	client := &recordingValkeyClient{builder: newOfflineBuilder(t)}
	store := NewEphemeralStore(client, WithKeyPrefix("odea:test:"), WithClock(ports.NewFakeClock(now)))

	if err := store.UpsertPresencesBatch(context.Background(), nil, time.Minute); err != nil {
		t.Fatalf("empty batch: %v", err)
	}
	if client.doMultiCalls != 0 {
		t.Fatalf("empty batch must not call DoMulti, got %d", client.doMultiCalls)
	}
	if err := store.UpsertPresencesBatch(context.Background(), []ports.SessionPresence{{SessionID: 1}}, 0); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("zero ttl err = %v, want ErrInvalidInput", err)
	}

	presences := []ports.SessionPresence{
		{
			SessionID:          30,
			LastSeenAt:         now,
			PulseState:         "alive_busy",
			Presence:           "busy",
			PresenceNote:       "Alice working",
			InTurn:             &inTurn,
			ActivityState:      "working",
			ActivityDetail:     "editing",
			ActivityBackground: true,
			ActivityAt:         &now,
			LastBusyAt:         &busyAt,
		},
		{
			SessionID:     10,
			ActivityState: "idle",
			ActivityAt:    &now,
		},
	}
	if err := store.UpsertPresencesBatch(context.Background(), presences, 2*time.Minute); err != nil {
		t.Fatalf("UpsertPresencesBatch: %v", err)
	}
	if client.doMultiCalls != 1 {
		t.Fatalf("expected 1 pipelined DoMulti call for %d presences, got %d", len(presences), client.doMultiCalls)
	}
	if len(client.lastCommands) != len(presences) {
		t.Fatalf("pipelined commands = %d, want %d", len(client.lastCommands), len(presences))
	}

	ttlMs := strconv.FormatInt(ttlMilliseconds(2*time.Minute), 10)
	for i, pres := range presences {
		cmd := client.lastCommands[i]
		if len(cmd) < 6 || cmd[2] != "1" || cmd[3] != store.presenceKey(pres.SessionID) {
			t.Fatalf("cmd[%d] = %v, unexpected header", i, cmd)
		}
		gotArgs := cmd[4:]
		wantArgs := presenceHashArgs(pres, ttlMs, now)
		if !reflect.DeepEqual(gotArgs, wantArgs) {
			t.Fatalf("cmd[%d] args = %v, want %v", i, gotArgs, wantArgs)
		}
		hash := make(map[string]string, (len(gotArgs)-1)/2)
		for k := 1; k+1 < len(gotArgs); k += 2 {
			hash[gotArgs[k]] = gotArgs[k+1]
		}
		decoded, err := decodePresenceHash(pres.SessionID, hash)
		if err != nil {
			t.Fatalf("decodePresenceHash(%d): %v", pres.SessionID, err)
		}
		want := pres
		if want.LastSeenAt.IsZero() {
			want.LastSeenAt = now
		}
		if !reflect.DeepEqual(decoded, want) {
			t.Fatalf("decoded[%d] = %+v, want %+v", i, decoded, want)
		}
	}

	boom := errors.New("valkey error")
	client.errAt = 1
	client.errToReturn = boom
	if err := store.UpsertPresencesBatch(context.Background(), presences, time.Minute); !errors.Is(err, boom) {
		t.Fatalf("error propagation = %v, want %v", err, boom)
	}
}
