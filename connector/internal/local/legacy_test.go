package local

import (
	"encoding/json"
	"errors"
	"io"
	"net"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

type recordedLegacyReq struct {
	V        int64             `json:"v"`
	Commande string            `json:"commande"`
	Signal   map[string]string `json:"signal"`
}

// olderService: an exchange with a service of the first protocol, French
// envelope and signals. It records the requests of its own version.
func olderService(t *testing.T, seen *[]recordedLegacyReq) func([]byte) (*Response, error) {
	return func(raw []byte) (*Response, error) {
		var req recordedLegacyReq
		if err := json.Unmarshal(raw, &req); err != nil {
			t.Fatal(err)
		}
		var rep string
		switch {
		case req.V != 1:
			rep = `{"v":1,"code":1,"sortie":"refus version : la commande parle le protocole 2, le connecteur le 1","notes":[]}`
		case req.Commande == "ping":
			rep = `{"v":1,"code":0,"sortie":"pong","notes":[],"connecteur":"1","version":"0.1.40","signaux":["arreter","demarrer","outils"]}`
		case req.Commande == "outils":
			rep = `{"v":1,"code":0,"sortie":"1 outil(s)","notes":[],"outils":[{"outil":"zcode","etat":"confirme","lancer":{"oui":false,"raison":"non"}}],"perimes":[{"chemin":"/x","genre":"skill"}]}`
		default:
			rep = `{"v":1,"code":0,"sortie":"arrêt","notes":[]}`
		}
		if req.V == 1 {
			*seen = append(*seen, req)
		}
		return decodeResponse([]byte(rep))
	}
}

func TestFallbackToOlderServiceForPingAndStop(t *testing.T) {
	var seen []recordedLegacyReq
	service := olderService(t, &seen)

	rep, err := askAgainBytes([]byte(`{"v":2,"command":"ping"}`), service)
	if err != nil || rep.Output() != "pong" || rep.String("connector") != "1" || rep.String("version") != "0.1.40" {
		t.Fatalf("ping: %v %v", rep, err)
	}
	if got := rep.Strings("signals"); len(got) < 3 || got[0] != contract.SignalStop || got[1] != contract.SignalStart || got[2] != contract.SignalTools {
		t.Errorf("signals: %v", got)
	}

	rep, err = askAgainBytes([]byte(`{"v":2,"command":"`+contract.SignalStop+`","signal":{"for":"0.2.0"}}`), service)
	if err != nil || rep.Code(1) != 0 {
		t.Fatalf("stop: %v %v", rep, err)
	}
	req := seen[len(seen)-1]
	if req.Commande != "arreter" || req.Signal["pour"] != "0.2.0" {
		t.Errorf("stop as sent: %+v", req)
	}

	rep, err = askAgainBytes([]byte(`{"v":2,"command":"`+contract.SignalTools+`","signal":null}`), service)
	if err != nil {
		t.Fatal(err)
	}
	toolsRaw, _ := rep.Field("tools")
	staleRaw, _ := rep.Field("stale")
	got, _ := json.Marshal([]json.RawMessage{toolsRaw, staleRaw})
	want := `[[{"launch":{"reason":"non","yes":false},"state":"confirmed","tool":"zcode"}],[{"kind":"skill","path":"/x"}]]`
	if string(got) != want {
		t.Errorf("views: %s", got)
	}

	// An agent command has no translation: the refusal is returned.
	rep, err = askAgainBytes([]byte(`{"v":2,"command":"read","args":{}}`), service)
	if err != nil || rep.Code(0) != 1 {
		t.Fatalf("command: %v %v", rep, err)
	}
}

func TestOlderVersionRefusalOnly(t *testing.T) {
	refusal := "refus version : la commande parle le protocole 2, le connecteur le 1"
	for _, c := range []struct {
		version, code int
		output        string
		older         bool
	}{
		{1, 1, refusal, true},
		{2, 1, refusal, false},
		{3, 1, refusal, false},
		{1, 1, "refus occupe : 8 commandes en cours", false},
		{1, 0, "pong", false},
	} {
		rep, err := NewResponse(struct {
			V      int    `json:"v"`
			Code   int    `json:"code"`
			Output string `json:"output"`
		}{c.version, c.code, c.output})
		if err != nil {
			t.Fatal(err)
		}
		if v, ok := olderVersion(rep, 2); ok != c.older || (ok && v != 1) {
			t.Errorf("%+v: %d %v", c, v, ok)
		}
	}
}

// pipeMachine: a peer of an unknown process, for a server fed by net.Pipe.
type pipeMachine struct{ contract.Machine }

func (pipeMachine) Peer(net.Conn) (int, int, error) { return 0, 0, errors.New("pipe") }

type watchSignal struct {
	Key  string `json:"key"`
	Tool string `json:"tool"`
}

func trialServer(watched chan watchSignal) *Server {
	return &Server{Machine: pipeMachine{}, Protocol: 2, MaxRequest: 1 << 20,
		places: make(chan struct{}, Concurrency),
		RawHandle: func(raw []byte, _ int, _ bool) []byte {
			var hdr struct {
				V int64 `json:"v"`
			}
			_ = json.Unmarshal(raw, &hdr)
			if hdr.V != 2 {
				b, _ := encode(struct {
					V      int      `json:"v"`
					Code   int      `json:"code"`
					Output string   `json:"output"`
					Notes  []string `json:"notes"`
				}{2, 1, "refus version : x", []string{}})
				return b
			}
			b, _ := encode(struct {
				V         int      `json:"v"`
				Code      int      `json:"code"`
				Output    string   `json:"output"`
				Notes     []string `json:"notes"`
				Connector string   `json:"connector"`
				Signals   []string `json:"signals"`
			}{2, 0, "pong", []string{}, "1", []string{contract.SignalStart, contract.SignalStop}})
			return b
		},
		RawLongSlots: map[string]RawLongCommand{
			contract.SignalWait: func(raw []byte, _ int, _ bool, c net.Conn) []byte {
				var req struct {
					Signal watchSignal `json:"signal"`
				}
				_ = json.Unmarshal(raw, &req)
				if req.Signal.Key == "refused" {
					b, _ := encode(struct {
						V      int      `json:"v"`
						Code   int      `json:"code"`
						Output string   `json:"output"`
						Notes  []string `json:"notes"`
					}{2, 1, "refus non_servie", []string{}})
					return b
				}
				watched <- req.Signal
				_, _ = io.Copy(io.Discard, c)
				return nil
			},
		},
	}
}

// open: a connection to the server, the request already written.
func open(t *testing.T, s *Server, query string) net.Conn {
	client, server := net.Pipe()
	t.Cleanup(func() { client.Close() })
	s.places <- struct{}{}
	go s.serve(server)
	if err := writeFrame(client, []byte(query)); err != nil {
		t.Fatal(err)
	}
	return client
}

type trialReply struct {
	Output     string   `json:"output"`
	Sortie     string   `json:"sortie"`
	Connector  string   `json:"connector"`
	Connecteur string   `json:"connecteur"`
	Signaux    []string `json:"signaux"`
}

func ask(t *testing.T, s *Server, query string) trialReply {
	raw, err := readFrame(open(t, s, query), 1<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	var rep trialReply
	if err := json.Unmarshal(raw, &rep); err != nil {
		t.Fatal(err)
	}
	return rep
}

func watch(t *testing.T, watched chan watchSignal, key string) {
	select {
	case s := <-watched:
		if s.Key != key || s.Tool != "zcode" {
			t.Errorf("watch: %+v", s)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the watch is not held")
	}
}

func TestCurrentProtocolEndToEnd(t *testing.T) {
	watched := make(chan watchSignal, 1)
	s := trialServer(watched)
	rep := ask(t, s, `{"v":2,"command":"ping"}`)
	if rep.Output != "pong" || rep.Sortie != "" || rep.Connector != "1" {
		t.Fatalf("%+v", rep)
	}
	open(t, s, `{"v":2,"command":"wait","signal":{"key":"sess_a","tool":"zcode"}}`)
	watch(t, watched, "sess_a")
}

// An older process still in memory: its ping is answered in its words, and its
// idle watch is held as before.
func TestOlderCallerOfNewService(t *testing.T) {
	watched := make(chan watchSignal, 1)
	s := trialServer(watched)
	rep := ask(t, s, `{"v":1,"commande":"ping"}`)
	if rep.Sortie != "pong" || rep.Connecteur != "1" || len(rep.Signaux) != 2 || rep.Signaux[0] != "demarrer" {
		t.Errorf("ping: %+v", rep)
	}
	rep = ask(t, s, `{"v":1,"commande":"attendre","signal":{"cle":"refused","outil":"zcode"}}`)
	if rep.Sortie != "refus non_servie" {
		t.Errorf("refused watch: %+v", rep)
	}
	// An older agent command is refused for its version, readably.
	rep = ask(t, s, `{"v":1,"commande":"lire","args":{}}`)
	if rep.Sortie != "refus version : x" {
		t.Errorf("command: %+v", rep)
	}
	open(t, s, `{"v":1,"commande":"attendre","signal":{"cle":"sess_b","outil":"zcode"}}`)
	watch(t, watched, "sess_b")
}
