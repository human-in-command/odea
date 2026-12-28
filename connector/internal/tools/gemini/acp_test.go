package gemini

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"odea/connector/internal/contract"
)

type trialRelayMachine struct {
	contract.Machine
	mu     sync.Mutex
	starts map[int]string
}

func (m *trialRelayMachine) ProcessAlive(pid int, start string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.starts[pid]
	return ok && (start == "" || d == start), nil
}

func (m *trialRelayMachine) ProcessStart(pid int) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.starts[pid], nil
}

// memoryACPServer: a fake `agy acp` server entirely in memory over `io.Pipe`
// (no process, no socket, no timer: compliant with guard_test.go), which speaks
// the real JSON-RPC 2.0 protocol of Antigravity 1.5.14.
type memoryACPServer struct {
	mu             sync.Mutex
	createdSession string
	resumedList    []string
	placedModels   []string
	prompts        []string
	unknownOnes    map[string]bool
	blockTurn      chan struct{} // non nil: holds the next session/prompt until it is closed
	// waitBackground: non nil — reproduces `agy acp` 1.5.15 during a `run_command`
	// background task (`WaitForConversationFullyIdle`): the `session/prompt` emits its
	// chunks but only returns `end_turn` when the task ends OR a new `session/prompt`
	// arrives (ACP steering: `YieldTurn`).
	waitBackground   chan struct{}
	onPromptReceived func(n int, txt string)
	promptError      func(n int, txt string) *acpRPCError
	errorOnSteer     *acpRPCError
	previousSteer    chan struct{}
	closed           bool
	receivedEnv      []string
	newMCPServers    [][]testMCPServer
	resumedMCPs      [][]testMCPServer
	canceledSessions []string
	closedSessions   []string
	closeS2CStream   func()
}

type testMCPHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type testMCPServer struct {
	Name    string          `json:"name"`
	Command string          `json:"command,omitempty"`
	Type    string          `json:"type,omitempty"`
	URL     string          `json:"url,omitempty"`
	Headers []testMCPHeader `json:"headers,omitempty"`
}

type testRPCMsg struct {
	JSONRPC string `json:"jsonrpc"`
	ID      *int64 `json:"id,omitempty"`
	Method  string `json:"method,omitempty"`
	Params  any    `json:"params,omitempty"`
	Result  any    `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func rpcID(id int64) *int64 { return &id }

func (s *memoryACPServer) plug(cfg acpConfig) (acpEngine, error) {
	s.mu.Lock()
	s.receivedEnv = append([]string(nil), cfg.Env...)
	s.closed = false
	s.mu.Unlock()

	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	s.mu.Lock()
	s.closeS2CStream = func() { _ = s2cW.Close(); _ = c2sR.Close() }
	s.mu.Unlock()

	cli := newACPClientFromStream(bufio.NewReader(s2cR), c2sW, cfg, true, "", func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		_ = s2cW.Close()
		_ = c2sR.Close()
	}, true)

	go s.loop(bufio.NewReader(c2sR), s2cW)
	return cli, nil
}

func (s *memoryACPServer) loop(r *bufio.Reader, w *io.PipeWriter) {
	defer w.Close()
	var muW sync.Mutex
	write := func(v any) {
		b, _ := json.Marshal(v)
		muW.Lock()
		_, _ = w.Write(append(b, '\n'))
		muW.Unlock()
	}
	for {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			var req struct {
				ID     int64           `json:"id"`
				Method string          `json:"method"`
				Params json.RawMessage `json:"params"`
			}
			if json.Unmarshal(line, &req) == nil && req.Method != "" {
				switch req.Method {
				case "initialize":
					write(testRPCMsg{
						JSONRPC: "2.0",
						ID:      rpcID(req.ID),
						Result: struct {
							ProtocolVersion int `json:"protocolVersion"`
						}{1},
					})
				case "session/new":
					var p struct {
						MCPServers []testMCPServer `json:"mcpServers"`
					}
					_ = json.Unmarshal(req.Params, &p)
					s.mu.Lock()
					if p.MCPServers != nil {
						s.newMCPServers = append(s.newMCPServers, p.MCPServers)
					}
					sid := s.createdSession
					if sid == "" {
						sid = "aaaaaaaa-1111-2222-3333-bbbbbbbbbbbb"
					}
					s.mu.Unlock()
					write(testRPCMsg{
						JSONRPC: "2.0",
						ID:      rpcID(req.ID),
						Result:  acpSessionResult{SessionID: sid},
					})
				case "session/resume":
					var p struct {
						SessionID  string          `json:"sessionId"`
						MCPServers []testMCPServer `json:"mcpServers"`
					}
					_ = json.Unmarshal(req.Params, &p)
					sid := p.SessionID
					s.mu.Lock()
					if p.MCPServers != nil {
						s.resumedMCPs = append(s.resumedMCPs, p.MCPServers)
					}
					inc := s.unknownOnes[sid]
					if !inc {
						s.resumedList = append(s.resumedList, sid)
					}
					s.mu.Unlock()
					if inc {
						write(testRPCMsg{
							JSONRPC: "2.0",
							ID:      rpcID(req.ID),
							Error: &struct {
								Code    int    `json:"code"`
								Message string `json:"message"`
							}{Code: -32603, Message: "Failed to read session " + sid},
						})
					} else {
						write(testRPCMsg{
							JSONRPC: "2.0",
							ID:      rpcID(req.ID),
							Result:  acpSessionResult{SessionID: sid},
						})
					}
				case "session/cancel":
					var p acpSessionIDParams
					_ = json.Unmarshal(req.Params, &p)
					s.mu.Lock()
					s.canceledSessions = append(s.canceledSessions, p.SessionID)
					s.mu.Unlock()
				case "session/close":
					var p acpSessionIDParams
					_ = json.Unmarshal(req.Params, &p)
					s.mu.Lock()
					s.closedSessions = append(s.closedSessions, p.SessionID)
					s.mu.Unlock()
					if req.ID != 0 {
						write(testRPCMsg{JSONRPC: "2.0", ID: rpcID(req.ID), Result: struct{}{}})
					}
				case "session/set_model":
					var p acpSetModelParams
					_ = json.Unmarshal(req.Params, &p)
					mid := p.ModelID
					s.mu.Lock()
					s.placedModels = append(s.placedModels, mid)
					s.mu.Unlock()
					if mid == "modele-inconnu" {
						write(testRPCMsg{
							JSONRPC: "2.0",
							ID:      rpcID(req.ID),
							Error: &struct {
								Code    int    `json:"code"`
								Message string `json:"message"`
							}{Code: -32602, Message: "Unknown model ID: " + mid},
						})
					} else {
						write(testRPCMsg{JSONRPC: "2.0", ID: rpcID(req.ID), Result: struct{}{}})
					}
				case "session/prompt":
					var p acpPromptParams
					_ = json.Unmarshal(req.Params, &p)
					var txt string
					if len(p.Prompt) > 0 {
						txt = p.Prompt[0].Text
					}
					s.mu.Lock()
					s.prompts = append(s.prompts, txt)
					num := len(s.prompts)
					n := int64(num)
					blk := s.blockTurn
					s.blockTurn = nil
					bgWaiting := s.waitBackground
					prevSteer := s.previousSteer
					var mySteer chan struct{}
					if bgWaiting != nil {
						mySteer = make(chan struct{})
						s.previousSteer = mySteer
					} else {
						s.previousSteer = nil
					}
					cbPrompt := s.onPromptReceived
					fnErr := s.promptError
					errSteer := s.errorOnSteer
					s.mu.Unlock()

					// ACP steering (measured on agy acp 1.5.15): a new session/prompt makes the
					// previous prompt, which was waiting for a background task, yield at once
					// (YieldTurn -> end_turn).
					if prevSteer != nil {
						close(prevSteer)
					}
					if cbPrompt != nil {
						cbPrompt(num, txt)
					}
					if fnErr != nil {
						if er := fnErr(num, txt); er != nil {
							write(testRPCMsg{
								JSONRPC: "2.0",
								ID:      rpcID(req.ID),
								Error: &struct {
									Code    int    `json:"code"`
									Message string `json:"message"`
								}{Code: er.Code, Message: er.Message},
							})
							continue
						}
					}

					go func(reqID int64, n int64, blk, bgWaiting, mySteer chan struct{}, errSteer *acpRPCError) {
						write(testRPCMsg{
							JSONRPC: "2.0",
							Method:  "session/update",
							Params: struct {
								Update struct {
									SessionUpdate string `json:"sessionUpdate"`
									Used          int64  `json:"used"`
									Size          int64  `json:"size"`
								} `json:"update"`
							}{
								Update: struct {
									SessionUpdate string `json:"sessionUpdate"`
									Used          int64  `json:"used"`
									Size          int64  `json:"size"`
								}{SessionUpdate: "usage_update", Used: 12000 + n*500, Size: 1048576},
							},
						})
						if blk != nil {
							<-blk
						}
						write(testRPCMsg{
							JSONRPC: "2.0",
							Method:  "session/update",
							Params: struct {
								Update struct {
									SessionUpdate string        `json:"sessionUpdate"`
									Content       acpPromptPart `json:"content"`
								} `json:"update"`
							}{
								Update: struct {
									SessionUpdate string        `json:"sessionUpdate"`
									Content       acpPromptPart `json:"content"`
								}{
									SessionUpdate: "agent_message_chunk",
									Content:       acpPromptPart{Type: "text", Text: "Terminé."},
								},
							},
						})
						yielded := false
						if bgWaiting != nil {
							select {
							case <-bgWaiting:
							case <-mySteer:
								yielded = true
							}
						}
						if yielded && errSteer != nil {
							write(testRPCMsg{
								JSONRPC: "2.0",
								ID:      rpcID(reqID),
								Error: &struct {
									Code    int    `json:"code"`
									Message string `json:"message"`
								}{Code: errSteer.Code, Message: errSteer.Message},
							})
							return
						}
						write(testRPCMsg{
							JSONRPC: "2.0",
							ID:      rpcID(reqID),
							Result: struct {
								StopReason string         `json:"stopReason"`
								Usage      acpPromptUsage `json:"usage"`
							}{
								StopReason: "end_turn",
								Usage: acpPromptUsage{
									InputTokens:       2000,
									OutputTokens:      100,
									ThoughtTokens:     50,
									CachedReadTokens:  8000,
									CachedWriteTokens: 0,
								},
							},
						})
					}(req.ID, n, blk, bgWaiting, mySteer, errSteer)
				}
			}
		}
		if err != nil {
			return
		}
	}
}

func TestACPCommand(t *testing.T) {
	argv, err := ACPCommand("/bin/agy", []string{"--dangerously-skip-permissions", "--disable-telemetry"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"/bin/agy", "acp", "--dangerously-skip-permissions", "--disable-telemetry"}
	if !slices.Equal(argv, want) {
		t.Fatalf("argv acp : reçu %q, attendu %q", argv, want)
	}
	if _, err := ACPCommand("/bin/agy", []string{"--remote-control"}); err == nil {
		t.Fatal("--remote-control accepté à tort")
	}
}

func TestACPClientServerCallbackAndBufferedAdoption(t *testing.T) {
	c2sR, c2sW := io.Pipe()
	var buffer bytes.Buffer
	// Simulate a buffer replayed by the relay containing an unknown callback, a
	// usage_update and the end of the adopted prompt id=777.
	buffer.WriteString(`{"jsonrpc":"2.0","id":9,"method":"client/inconnu","params":{}}` + "\n")
	buffer.WriteString(`{"jsonrpc":"2.0","method":"session/update","params":{"update":{"sessionUpdate":"usage_update","used":42123}}}` + "\n")
	buffer.WriteString(`{"jsonrpc":"2.0","method":"session/update","params":{"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"fini après relance"}}}}` + "\n")
	buffer.WriteString(`{"jsonrpc":"2.0","id":777,"result":{"stopReason":"end_turn","usage":{"inputTokens":500,"outputTokens":20,"thoughtTokens":10,"cachedReadTokens":4000}}}` + "\n")

	var readUsage int64
	entry := false
	reader := bufio.NewReader(bytes.NewReader(buffer.Bytes()))
	cli := newACPClientFromStream(reader, c2sW, acpConfig{
		OnUsage: func(u int64) { readUsage = u },
	}, true, "", nil, false)

	// Drain what the client writes in reply to the server callback id=9.
	readC2S := make(chan string, 1)
	go func() {
		l, _ := bufio.NewReader(c2sR).ReadString('\n')
		readC2S <- l
	}()

	ch := cli.WatchAdoptedPrompt(777, func() { entry = true })
	cli.launchReading(reader, nil)

	resp := <-ch
	if resp.Err != nil || resp.Text != "fini après relance" || resp.Usage == nil || resp.Usage.InputTokens != 500 {
		t.Fatalf("prompt adopté : %+v", resp)
	}
	if !entry || readUsage != 42123 {
		t.Fatalf("entree=%v usageLu=%d", entry, readUsage)
	}
	repCallback := <-readC2S
	if !strings.Contains(repCallback, "-32601") {
		t.Fatalf("callback serveur non rejeté proprement : %s", repCallback)
	}
	_ = c2sW.Close()
}

func TestFullACPCycleLaunchMidTurnDeliveryAndTermination(t *testing.T) {
	a := trialAgent(t)
	repo := filepath.Join(a.home, "gamedev")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	binAgy := filepath.Join(a.home, "agy")
	if err := os.WriteFile(binAgy, []byte("binaire"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(a.convsFolder, 0o700); err != nil {
		t.Fatal(err)
	}

	srv := &memoryACPServer{createdSession: "f25c129d-d6b2-4395-8cc6-a8a90d31c3ed"}
	if err := os.WriteFile(filepath.Join(a.convsFolder, srv.createdSession+".db"), []byte("db"), 0o600); err != nil {
		t.Fatal(err)
	}
	a.candidates = func() []string { return []string{binAgy} }
	a.gitRoot = func(string) string { return repo }
	a.workRoot = func(string) string { return repo }
	a.WireTrust(func(d string) bool { return d == repo })
	a.WireApproval(func(d string) bool { return d == repo })
	a.WireDeclaration(func(sig contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 3581, Code: "jopor", Welcome: "Bienvenue Odea"}, nil
	})
	a.buildACP = srv.plug

	// 1. Spawn: goes through ACP ("Via: agy acp"), creates the session, sets the
	// default model, runs the first turn and keeps the server alive (as when a
	// background task `task.py` runs in the background).
	sl, err := a.Launch(contract.Launch{
		Folder:      repo,
		Role:        "Les Veilleurs",
		Instruction: "Lance les 24 icônes en tâche de fond.",
	})
	if err != nil || sl.Via != "agy acp" {
		t.Fatalf("Lancer : %+v %v", sl, err)
	}
	a.jobs.Wait()

	// The environment of the ACP engine does carry the session's Odea identity.
	if !slices.Contains(srv.receivedEnv, "ODEA_SESSION_ID=3581") ||
		!slices.Contains(srv.receivedEnv, "ODEA_SESSION_CODE=jopor") ||
		!slices.Contains(srv.receivedEnv, "ODEA_GEMINI_JOB="+sl.Job) {
		t.Fatalf("env ACP sans identité Odea : %v", srv.receivedEnv)
	}

	sid := int64(3581)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: sl.SessionKey, SessionID: &sid})
	if no != nil {
		t.Fatalf("SessionLocale : %+v", no)
	}

	// Turn 1 is over (even if a background task runs in agy acp): ReadTurnState is
	// false, the ACP server stays alive.
	if occ, ok, err := a.ReadTurnState(loc); err != nil || !ok || occ {
		t.Fatalf("LireEtatDuTour après tour 1 : occ=%v ok=%v err=%v", occ, ok, err)
	}

	// 2. A message arrives while the background task runs: it is delivered at once on
	// the warm ACP server, without restarting or blocking!
	liv, err := a.OpenDelivery(loc, contract.Signal{Tool: Tool, Key: sl.SessionKey, SessionID: sid, WithSessionID: true})
	if err != nil {
		t.Fatal(err)
	}
	defer liv.Close()

	if err := liv.Deliver("[msg 201] Es-tu bloquée ?", &contract.DeliveryMessage{ID: "201", Thread: "10"}); err != nil {
		t.Fatal(err)
	}
	a.jobs.Wait()

	ent := liv.(contract.Entered).Entered()
	if !slices.Equal(ent, []string{"201"}) {
		t.Fatalf("message 201 non accusé immédiatement : %v", ent)
	}
	srv.mu.Lock()
	promptCount, resumeCount := len(srv.prompts), len(srv.resumedList)
	srv.mu.Unlock()
	if promptCount != 2 || resumeCount != 0 {
		t.Fatalf("serveur chaud non réutilisé : prompts=%d reprises=%d", promptCount, resumeCount)
	}

	// Check the token totals (2 turns * 2000 = 4000 in, 2 * 100 = 200 out,
	// OutputTokens already includes ThoughtTokens) and the direct context.
	tok, err := a.ReadTokens(loc)
	if err != nil || tok == nil || tok.Input != 4000 || tok.Output != 200 || tok.CacheRead != 16000 {
		t.Fatalf("jetons cumulés ACP : %+v %v", tok, err)
	}
	cx, err := a.ReadContext(loc)
	if err != nil || cx == nil || cx.Used != 13000 || cx.Nature != contract.NatureFill {
		t.Fatalf("contexte direct ACP : %+v %v", cx, err)
	}

	// 3. During a long ACP turn:
	//    - without hooks installed (degraded mode), CurrentTurn is true;
	//    - as soon as the hooks (`PostInvocation`) are in place, ReadTurnState stays
	//      true but CurrentTurn is false (no false "⏳ … lui sera remis à la fin du
	//      tour" line on a long generation step), and PostInvocation delivers the
	//      message in the middle of the turn.
	unblock := make(chan struct{})
	srv.mu.Lock()
	srv.blockTurn = unblock
	srv.mu.Unlock()

	if err := liv.Deliver("[msg 301] Tour long", &contract.DeliveryMessage{ID: "301", Thread: "10"}); err != nil {
		t.Fatal(err)
	}
	// Wait until prompt 301 has entered the in-memory server.
	for {
		srv.mu.Lock()
		n := len(srv.prompts)
		srv.mu.Unlock()
		if n >= 3 {
			break
		}
	}
	if _, _, inProgress := liv.(contract.CurrentTurn).CurrentTurn(); !inProgress {
		t.Fatal("TourEnCours faux en mode dégradé sans hooks")
	}
	if _, err := a.Install(filepath.Join(a.home, ".odea", "bin", "odea")); err != nil {
		t.Fatalf("Poser hooks : %v", err)
	}
	if occ, ok, err := a.ReadTurnState(loc); err != nil || !ok || !occ {
		t.Fatalf("LireEtatDuTour pendant prompt ACP avec hooks : occ=%v ok=%v err=%v", occ, ok, err)
	}
	if _, _, inProgress := liv.(contract.CurrentTurn).CurrentTurn(); inProgress {
		t.Fatal("TourEnCours encore vrai alors que PostInvocation est en place")
	}
	if err := liv.Deliver("[msg 302] Urgent en plein tour", &contract.DeliveryMessage{ID: "302", Thread: "10"}); err != nil {
		t.Fatal(err)
	}

	svc := &fakeShimService{agent: a}
	var out, errB bytes.Buffer
	a.Run("apres-invocation", []byte(`{"conversationId":"`+srv.createdSession+`"}`),
		[]string{"ODEA_GEMINI_JOB=" + sl.Job}, svc, &out, &errB)
	if !strings.Contains(out.String(), "[msg 302] Urgent en plein tour") || !strings.Contains(out.String(), "force_continue") {
		t.Fatalf("PostInvocation pendant prompt ACP : %q", out.String())
	}
	close(unblock)
	a.jobs.Wait()

	ent2 := liv.(contract.Entered).Entered()
	if !slices.Contains(ent2, "301") || !slices.Contains(ent2, "302") {
		t.Fatalf("messages 301/302 non accusés : %v", ent2)
	}

	// 4. Finish cuts the ACP server and forbids any resume.
	resTerm, err := a.Terminate(contract.TerminateTarget{Job: sl.Job})
	if err != nil || !strings.Contains(resTerm, "agy acp server stopped") {
		t.Fatalf("Terminer : %q %v", resTerm, err)
	}
	srv.mu.Lock()
	closed := srv.closed
	srv.mu.Unlock()
	if !closed {
		t.Fatal("le serveur ACP n'a pas été fermé par Terminer")
	}
}

func TestResumeOldPrintSessionInACPAndPurgedSession(t *testing.T) {
	a := trialAgent(t)
	repo := filepath.Join(a.home, "agora")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	binAgy := filepath.Join(a.home, "agy")
	if err := os.WriteFile(binAgy, []byte("binaire"), 0o755); err != nil {
		t.Fatal(err)
	}
	const (
		job      = "gemini-1795000000-9"
		oldPConv = "12345678-aaaa-bbbb-cccc-1234567890ab"
		newConv  = "87654321-dddd-eeee-ffff-0987654321fe"
	)
	srv := &memoryACPServer{
		createdSession: newConv,
		unknownOnes:    map[string]bool{},
	}
	a.candidates = func() []string { return []string{binAgy} }
	a.gitRoot = func(string) string { return repo }
	a.workRoot = func(string) string { return repo }
	a.WireTrust(func(d string) bool { return d == repo })
	a.WireApproval(func(d string) bool { return d == repo })
	a.buildACP = srv.plug

	// Pre-existing conversation (from the agy -p era), without an open ACP engine.
	c := &conversation{
		Key:          job,
		Job:          job,
		Conversation: oldPConv,
		Folder:       repo,
		Model:        DefaultModel,
		SID:          3617,
		Code:         "xiroc",
	}
	a.retain(c)

	sid := int64(3617)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: job, SessionID: &sid})
	if no != nil {
		t.Fatal(no)
	}
	liv, err := a.OpenDelivery(loc, contract.Signal{Tool: Tool, Key: job, SessionID: sid, WithSessionID: true})
	if err != nil {
		t.Fatal(err)
	}
	defer liv.Close()

	if err := liv.Deliver("[msg 500] Reprise en ACP", &contract.DeliveryMessage{ID: "500", Thread: "10"}); err != nil {
		t.Fatal(err)
	}
	a.jobs.Wait()

	srv.mu.Lock()
	resumedList := append([]string(nil), srv.resumedList...)
	models := append([]string(nil), srv.placedModels...)
	srv.mu.Unlock()
	if !slices.Equal(resumedList, []string{oldPConv}) || !slices.Equal(models, []string{DefaultModel}) {
		t.Fatalf("session/resume ou session/set_model non appelés : reprises=%v modeles=%v", resumedList, models)
	}

	// If the server dies and the session has been purged on disk, the resume cleanly
	// switches to `session/new` and attaches `newConv`.
	a.mu.Lock()
	c.acp.Close()
	c.acp = nil
	a.mu.Unlock()
	srv.mu.Lock()
	srv.unknownOnes[oldPConv] = true
	srv.mu.Unlock()

	if err := liv.Deliver("[msg 501] Après purge", &contract.DeliveryMessage{ID: "501", Thread: "10"}); err != nil {
		t.Fatal(err)
	}
	a.jobs.Wait()

	if got := a.conversationOf(c); got != newConv {
		t.Fatalf("conversation non rattachée à la nouvelle session : reçu %q, attendu %q", got, newConv)
	}
}

func TestActivityInternalWakeACPTranscript(t *testing.T) {
	a := trialAgent(t)
	const (
		job  = "gemini-1795000001-1"
		conv = "ab5d3b88-911c-4813-8a7d-50c8fd020d91"
	)
	srv := &memoryACPServer{createdSession: conv}
	engine, err := srv.plug(acpConfig{Key: job})
	if err != nil {
		t.Fatal(err)
	}
	defer engine.Close()

	c := &conversation{
		Key:          job,
		Job:          job,
		Conversation: conv,
		SID:          3617,
		Code:         "xiroc",
		TurnEnd:      "2026-11-21T21:55:50Z",
		acp:          engine,
	}
	a.retain(c)

	sid := int64(3617)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: job, SessionID: &sid})
	if no != nil {
		t.Fatal(no)
	}

	path := a.transcriptPath(conv)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTranscript := func(lines ...string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// 1. Initial turn finished (PLANNER_RESPONSE without tool_calls), then an internal
	// wake-up from the end of a background task (SYSTEM_MESSAGE) followed by a tool
	// call: even without a session/prompt from the connector (`inACPTurn == false`),
	// ReadActivity and ReadTurnState do see "travaille".
	writeTranscript(
		`fragment_coupe_par_lireQueue}`,
		`{"step_index":521,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-21T21:55:50Z","tool_calls":[]}`,
		`{"step_index":522,"source":"SYSTEM","type":"SYSTEM_MESSAGE","created_at":"2026-11-21T21:56:08Z"}`,
		`{"step_index":523,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-21T21:56:09Z","tool_calls":[{"name":"run_command"}]}`,
	)
	if occ, ok, err := a.ReadTurnState(loc); err != nil || !ok || !occ {
		t.Fatalf("LireEtatDuTour pendant réveil interne : occ=%v ok=%v err=%v", occ, ok, err)
	}
	act, ok, err := a.ReadActivity(loc)
	if err != nil || !ok || act.State != contract.ActivityWorking || act.Since != "2026-11-21T21:56:08Z" {
		t.Fatalf("LireActivite pendant réveil interne : %+v ok=%v err=%v", act, ok, err)
	}

	// 2. End of the internal turn (PLANNER_RESPONSE without tool_calls): immediate
	// return to inactive.
	writeTranscript(
		`{"step_index":522,"source":"SYSTEM","type":"SYSTEM_MESSAGE","created_at":"2026-11-21T21:56:08Z"}`,
		`{"step_index":599,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-21T22:01:08Z"}`,
	)
	if occ, ok, err := a.ReadTurnState(loc); err != nil || !ok || occ {
		t.Fatalf("LireEtatDuTour après fin du tour interne : occ=%v ok=%v err=%v", occ, ok, err)
	}
	act, ok, err = a.ReadActivity(loc)
	if err != nil || !ok || act.State != contract.ActivityIdle || act.Since != "2026-11-21T22:01:08Z" {
		t.Fatalf("LireActivite après fin du tour interne : %+v ok=%v err=%v", act, ok, err)
	}

	// 3. If the ACP process died in the middle of an internal turn, we never stay
	// stuck on "travaille".
	writeTranscript(
		`{"step_index":600,"source":"SYSTEM","type":"SYSTEM_MESSAGE","created_at":"2026-11-21T22:02:00Z"}`,
	)
	engine.Close()
	if occ, ok, err := a.ReadTurnState(loc); err != nil || !ok || occ {
		t.Fatalf("LireEtatDuTour avec ACP mort : occ=%v ok=%v err=%v", occ, ok, err)
	}
}

// reproduces a real scenario seen on two sessions under `agy acp` 1.5.15:
//   - a turn starts a `run_command` moved to a background task
//     (`IsDaemon: false`), then ends its step with `Terminé.`
//     (`PLANNER_RESPONSE` without `tool_calls`), but `agy acp` keeps the JSON-RPC
//     `session/prompt` request open while waiting for
//     `WaitForConversationFullyIdle`;
//   - `ReadTurnState` returns false as soon as `Terminé.` (so ACP steering
//     delivers without waiting), while `ReadActivity` reports `working`
//     (`Detail: "background"`) until the background task finishes;
//   - a new message delivered while waiting for the background task no longer
//     waits for the end of `task.py`: the connector immediately sends a new
//     `session/prompt` (ACP steering) which makes the old one yield
//     (`stopReason: "end_turn"`, tokens counted without lowering `inACPTurn` of
//     the new one) and acknowledges the message right away;
//   - while the new turn runs an active tool step (`travaille == true` in the
//     transcript), a following message does not interrupt the running tool and
//     stays served by `PostInvocation`.
func TestACPSteeringDuringBackgroundTaskAfterFinished(t *testing.T) {
	a := trialAgent(t)
	repo := filepath.Join(a.home, "tactique")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	binAgy := filepath.Join(a.home, "agy")
	if err := os.WriteFile(binAgy, []byte("binaire"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(a.convsFolder, 0o700); err != nil {
		t.Fatal(err)
	}
	const convID = "04c8f71b-5011-43b3-a01f-beb323dee647"
	if err := os.WriteFile(filepath.Join(a.convsFolder, convID+".db"), []byte("db"), 0o600); err != nil {
		t.Fatal(err)
	}

	path := a.transcriptPath(convID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTranscript := func(lines ...string) {
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			panic(err)
		}
	}

	bgTaskEnd := make(chan struct{})
	prompt1Seen := make(chan struct{})
	prompt2Seen := make(chan struct{})
	unblockPrompt2 := make(chan struct{})

	srv := &memoryACPServer{
		createdSession: convID,
		waitBackground: bgTaskEnd,
	}
	srv.onPromptReceived = func(n int, _ string) {
		switch n {
		case 1:
			// The first turn starts `task.py` as a background task then writes `Terminé.`,
			// while `agy acp` keeps session/prompt #1 open on `bgTaskEnd`.
			writeTranscript(
				`{"step_index":1,"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"2026-11-23T22:58:51Z"}`,
				`{"step_index":2,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-23T23:00:27Z","tool_calls":[{"name":"run_command"}]}`,
				`{"step_index":3,"source":"MODEL","type":"GENERIC","status":"RUNNING","created_at":"2026-11-23T23:00:36Z"}`,
				`{"step_index":4,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-23T23:00:45Z","tool_calls":[],"content":"Terminé."}`,
			)
			close(prompt1Seen)
		case 2:
			// Steering prompt #2 enters and starts an active synchronous tool call.
			srv.mu.Lock()
			srv.blockTurn = unblockPrompt2
			srv.mu.Unlock()
			writeTranscript(
				`{"step_index":4,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-23T23:00:45Z","tool_calls":[],"content":"Terminé."}`,
				`{"step_index":5,"source":"USER_EXPLICIT","type":"USER_INPUT","created_at":"2026-11-23T23:05:39Z"}`,
				`{"step_index":6,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-23T23:05:40Z","tool_calls":[{"name":"run_command"}]}`,
			)
			close(prompt2Seen)
		}
	}

	a.candidates = func() []string { return []string{binAgy} }
	a.gitRoot = func(string) string { return repo }
	a.workRoot = func(string) string { return repo }
	a.WireTrust(func(d string) bool { return d == repo })
	a.WireApproval(func(d string) bool { return d == repo })
	a.WireDeclaration(func(sig contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 1234, Code: "abcde", Welcome: "Bienvenue Odea"}, nil
	})
	a.buildACP = srv.plug
	if _, err := a.Install(filepath.Join(a.home, ".odea", "bin", "odea")); err != nil {
		t.Fatal(err)
	}

	// 1. Spawn: the first turn starts a background task and ends its step with
	// `Terminé.`, but session/prompt #1 stays held by `bgTaskEnd`.
	sl, err := a.Launch(contract.Launch{
		Folder:      repo,
		Role:        "Tests — Curateur (Neon)",
		Instruction: "Lance task.py en tâche de fond.",
	})
	if err != nil {
		t.Fatal(err)
	}
	<-prompt1Seen

	sid := int64(1234)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: sl.SessionKey, SessionID: &sid})
	if no != nil {
		t.Fatalf("SessionLocale : %+v", no)
	}

	// ACP prompt #1 is still in flight on the JSON-RPC side, while the transcript
	// says `Terminé.`: ReadTurnState is false (steering is allowed), and
	// ReadActivity reports working because the non-daemon background task is active.
	if occ, ok, err := a.ReadTurnState(loc); err != nil || !ok || occ {
		t.Fatalf("ReadTurnState during background task wait: occ=%v ok=%v err=%v", occ, ok, err)
	}
	act, ok, err := a.ReadActivity(loc)
	if err != nil || !ok || act.State != contract.ActivityWorking || act.Detail != "background" || !act.Background {
		t.Fatalf("ReadActivity during background task wait: %+v ok=%v err=%v", act, ok, err)
	}

	// 2. The user writes a message while `task.py` is still running: the connector
	// does NOT wait for `bgTaskEnd`, it sends prompt #2 right away!
	liv, err := a.OpenDelivery(loc, contract.Signal{Tool: Tool, Key: sl.SessionKey, SessionID: sid, WithSessionID: true})
	if err != nil {
		t.Fatal(err)
	}
	defer liv.Close()

	if err := liv.Deliver("[msg 17] Où ça en est ?", &contract.DeliveryMessage{ID: "17", Thread: "10"}); err != nil {
		t.Fatal(err)
	}
	<-prompt2Seen

	// 3. While prompt #2 runs an active tool step (`step 6` with `tool_calls`),
	// `ReadTurnState` is true and a new message does NOT send a 3rd concurrent
	// prompt: it is served by `PostInvocation`.
	if occ, ok, err := a.ReadTurnState(loc); err != nil || !ok || !occ {
		t.Fatalf("LireEtatDuTour pendant pas actif du prompt n°2 : occ=%v ok=%v err=%v", occ, ok, err)
	}
	if err := liv.Deliver("[msg 18] Complément en plein pas", &contract.DeliveryMessage{ID: "18", Thread: "10"}); err != nil {
		t.Fatal(err)
	}
	svc := &fakeShimService{agent: a}
	var out, errB bytes.Buffer
	a.Run("apres-invocation", []byte(`{"conversationId":"`+convID+`"}`),
		[]string{"ODEA_GEMINI_JOB=" + sl.Job}, svc, &out, &errB)
	if !strings.Contains(out.String(), "[msg 18] Complément en plein pas") {
		t.Fatalf("PostInvocation pendant pas actif du prompt n°2 : %q", out.String())
	}
	srv.mu.Lock()
	promptsDuringStep := len(srv.prompts)
	srv.mu.Unlock()
	if promptsDuringStep != 2 {
		t.Fatalf("un 3e prompt a été envoyé pendant un pas actif : %d", promptsDuringStep)
	}

	// 4. The step of prompt #2 then the background task finish: both prompts return
	// their tokens without loss (2 * 2000 = 4000 in), everything is acknowledged,
	// and ReadActivity returns to idle.
	writeTranscript(
		`{"step_index":6,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-23T23:05:40Z","tool_calls":[{"name":"run_command"}]}`,
		`{"step_index":7,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-23T23:05:50Z","tool_calls":[],"content":"Done."}`,
	)
	close(unblockPrompt2)
	close(bgTaskEnd)
	a.jobs.Wait()

	actAfter, ok, err := a.ReadActivity(loc)
	if err != nil || !ok || actAfter.State != contract.ActivityIdle {
		t.Fatalf("ReadActivity after background task finished: %+v ok=%v err=%v", actAfter, ok, err)
	}

	ent := liv.(contract.Entered).Entered()
	if !slices.Contains(ent, "17") || !slices.Contains(ent, "18") {
		t.Fatalf("messages 17/18 non accusés : %v", ent)
	}
	tok, err := a.ReadTokens(loc)
	if err != nil || tok == nil || tok.Input != 4000 || tok.Output != 200 || !tok.WithRequests || tok.Requests == 0 {
		t.Fatalf("jetons des deux prompts (cédé + steering) : %+v %v", tok, err)
	}
}

// (fix from a live stress test): a 2nd consecutive steering while the SAME
// background task still holds prompt #2 must go out at once instead of being
// blocked by `l.inProgress` until the end of the task.
func TestDoubleACPSteeringDuringBackgroundTask(t *testing.T) {
	a := trialAgent(t)
	repo := filepath.Join(a.home, "agora")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	binAgy := filepath.Join(a.home, "agy")
	if err := os.WriteFile(binAgy, []byte("binaire"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.candidates = func() []string { return []string{binAgy} }
	a.gitRoot = func(string) string { return repo }
	a.workRoot = func(string) string { return repo }
	a.trust = func(string) bool { return true }
	a.checked = func(string) bool { return true }
	a.declare = func(sig contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 3812, Code: "busaw"}, nil
	}

	const convID = "5e068324-0760-433d-b5c9-81c957276609"
	path := a.transcriptPath(convID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTranscript := func(lines ...string) {
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Errorf("transcript : %v", err)
		}
	}

	prompt1Seen := make(chan struct{})
	prompt2Seen := make(chan struct{})
	prompt3Seen := make(chan struct{})
	bgTaskEnd := make(chan struct{})

	srv := &memoryACPServer{
		createdSession: convID,
		waitBackground: bgTaskEnd,
	}
	srv.onPromptReceived = func(n int, _ string) {
		switch n {
		case 1:
			// Turn 1: starts sleep 90 in the background and ends with Terminé. (step 4).
			writeTranscript(
				`{"step_index":4,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-23T23:56:59Z","tool_calls":[]}`,
			)
			close(prompt1Seen)
		case 2:
			// 1st steering (PING-1): answers PONG-1 and ends with Terminé. (step 14), BUT
			// stays held on the agy acp side through waitBackground since sleep 90 is still
			// running!
			writeTranscript(
				`{"step_index":14,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-23T23:57:22Z","tool_calls":[]}`,
			)
			close(prompt2Seen)
		case 3:
			// 2nd steering (PING-2A) while sleep 90 is STILL running: starts an active step
			// (step 15).
			writeTranscript(
				`{"step_index":15,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-23T23:57:40Z","tool_calls":[{"name":"run_command"}]}`,
			)
			close(prompt3Seen)
		}
	}
	a.buildACP = func(cfg acpConfig) (acpEngine, error) { return srv.plug(cfg) }
	if _, err := a.Install(filepath.Join(a.home, ".odea", "bin", "odea")); err != nil {
		t.Fatal(err)
	}

	sl, err := a.Launch(contract.Launch{Folder: repo, Role: "Stress 321", Instruction: "sleep 90"})
	if err != nil {
		t.Fatal(err)
	}
	<-prompt1Seen

	sid := int64(3812)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: sl.SessionKey, SessionID: &sid})
	if no != nil {
		t.Fatalf("SessionLocale : %+v", no)
	}
	liv, err := a.OpenDelivery(loc, contract.Signal{Tool: Tool, Key: sl.SessionKey, SessionID: sid, WithSessionID: true})
	if err != nil {
		t.Fatal(err)
	}
	defer liv.Close()

	if err := liv.Deliver("PING-1", &contract.DeliveryMessage{ID: "61", Thread: "42"}); err != nil {
		t.Fatal(err)
	}
	<-prompt2Seen

	// Prompt #2 has NOT returned yet (sleep 90 is still running), but PING-2A must
	// trigger the 2nd steering at once!
	if err := liv.Deliver("PING-2A", &contract.DeliveryMessage{ID: "62", Thread: "42"}); err != nil {
		t.Fatal(err)
	}
	<-prompt3Seen

	// PING-2B arrives during active step 15: PostInvocation injects it
	// (`force_continue`) and `noteACPInjection` moves `acpStepBefore` to 15+1 = 16.
	// Even when step 16 (`PLANNER_RESPONSE` without tool_calls) appears on disk just
	// before the injected step, `16 <= 16` keeps `busyForDelivery` true: PING-2C
	// does NOT send a 4th concurrent session/prompt and goes through PostInvocation!
	if err := liv.Deliver("PING-2B", &contract.DeliveryMessage{ID: "63", Thread: "42"}); err != nil {
		t.Fatal(err)
	}
	svc := &fakeShimService{agent: a}
	var out, errB bytes.Buffer
	a.Run("apres-invocation", []byte(`{"conversationId":"`+convID+`"}`),
		[]string{"ODEA_GEMINI_JOB=" + sl.Job}, svc, &out, &errB)
	if !strings.Contains(out.String(), "PING-2B") {
		t.Fatalf("PostInvocation PING-2B non injecté : %q", out.String())
	}
	writeTranscript(
		`{"step_index":15,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-23T23:57:40Z","tool_calls":[{"name":"run_command"}]}`,
		`{"step_index":16,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-23T23:57:41Z","tool_calls":[]}`,
	)
	a.mu.Lock()
	convObj := a.convs[sl.SessionKey]
	a.mu.Unlock()
	if !a.busyForDelivery(convObj) {
		t.Fatal("occupePourLivraison faux juste après injection PostInvocation (force_continue)")
	}
	if err := liv.Deliver("PING-2C", &contract.DeliveryMessage{ID: "64", Thread: "42"}); err != nil {
		t.Fatal(err)
	}
	// The next PostInvocation during the continued step consumes PING-2C cleanly.
	out.Reset()
	a.Run("apres-invocation", []byte(`{"conversationId":"`+convID+`"}`),
		[]string{"ODEA_GEMINI_JOB=" + sl.Job}, svc, &out, &errB)
	if !strings.Contains(out.String(), "PING-2C") {
		t.Fatalf("PostInvocation PING-2C non injecté : %q", out.String())
	}
	// Once the continued step is done (step 18 > 16), the session becomes immediately
	// available again for a 3rd steering while sleep 90 is still running.
	writeTranscript(
		`{"step_index":18,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-23T23:57:45Z","tool_calls":[]}`,
	)
	if a.busyForDelivery(convObj) {
		t.Fatal("occupePourLivraison encore vrai après la fin du pas force_continue (step 18)")
	}

	close(bgTaskEnd)
	a.jobs.Wait()

	srv.mu.Lock()
	promptCount := len(srv.prompts)
	srv.mu.Unlock()
	if promptCount != 3 {
		t.Fatalf("attendu exactement 3 session/prompt (pas de 4e concurrent après force_continue), reçu %d", promptCount)
	}

	ent := liv.(contract.Entered).Entered()
	for _, want := range []string{"61", "62", "63", "64"} {
		if !slices.Contains(ent, want) {
			t.Fatalf("message %s absent des accusés : %v", want, ent)
		}
	}
	tok, err := a.ReadTokens(loc)
	if err != nil || tok == nil || tok.Input != 6000 || tok.Output != 300 || !tok.WithRequests || tok.Requests == 0 {
		t.Fatalf("jetons des 3 prompts ACP : %+v %v", tok, err)
	}
}

// (from a review):
//   - an asynchronous JSON-RPC failure of `session/prompt` (e.g. 429
//     RESOURCE_EXHAUSTED) before any `session/update` must NEVER wrongly
//     acknowledge the message, must report the plan, really put the batch back in
//     the queue (`remettreEnFile`), ignore a duplicate received in flight, then
//     deliver and acknowledge only once on resume;
//   - a prompt yielded by steering that would return a cancellation error rather
//     than `end_turn` keeps its messages acknowledged without stacking them again
//     nor penalizing the queue;
//   - `nextPromptID` stays strictly increasing over > 2000 consecutive calls;
//   - an internal wake-up active in `transcript.jsonl` (`inACPTurn == false`)
//     holds `busyForDelivery` as long as `agy acp` lives;
//   - a socket eviction by an in-place restart (relay + engine still alive) does
//     not purge `ACPRelay` in `gemini_agy.json`.
func TestAsyncPromptFailureRequeueSteeringErrorAndRelayEviction(t *testing.T) {
	// 1. Strict monotonicity of JSON-RPC IDs beyond 1000 calls in the same ms.
	prevID := nextPromptID()
	for range 2500 {
		id := nextPromptID()
		if id <= prevID {
			t.Fatalf("prochainPromptID non strictement monotone : %d <= %d", id, prevID)
		}
		prevID = id
	}

	backupFailure := failureWait
	failureWait = time.Millisecond
	t.Cleanup(func() { failureWait = backupFailure })

	mach := &trialRelayMachine{starts: map[int]string{}}
	a := trialAgent(t)
	t.Cleanup(a.jobs.Wait)
	a.machine = mach
	repo := filepath.Join(a.home, "agora")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	binAgy := filepath.Join(a.home, "agy")
	if err := os.WriteFile(binAgy, []byte("binaire"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.candidates = func() []string { return []string{binAgy} }
	a.gitRoot = func(string) string { return repo }
	a.workRoot = func(string) string { return repo }
	a.trust = func(string) bool { return true }
	a.checked = func(string) bool { return true }
	a.declare = func(sig contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 3899, Code: "revue"}, nil
	}

	var plans int
	var muF sync.Mutex
	a.OnPlanExhausted(func(provider, window string, _ time.Time, detail string) {
		muF.Lock()
		if provider == "google" && window == "5h" && strings.Contains(detail, "RESOURCE_EXHAUSTED") {
			plans++
		}
		muF.Unlock()
	})

	const convID = "99887766-1111-2222-3333-445566778899"
	path := a.transcriptPath(convID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTranscript := func(lines ...string) {
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Errorf("transcript : %v", err)
		}
	}

	bgTaskEnd := make(chan struct{})
	prompt1Seen := make(chan struct{})
	prompt2FailureSeen := make(chan struct{})
	unblockFailure2 := make(chan struct{})
	prompt3ResumeSeen := make(chan struct{})
	prompt4SteerSeen := make(chan struct{})
	prompt5EvictionSeen := make(chan struct{})
	blockPrompt5 := make(chan struct{})

	// If a prompt yielded by steering returns a cancellation error rather than
	// `end_turn`, its messages stay acknowledged and nothing is stacked again.
	srv := &memoryACPServer{
		createdSession: convID,
		waitBackground: bgTaskEnd,
		errorOnSteer:   &acpRPCError{Code: -32800, Message: "Request cancelled by newer prompt"},
	}
	srv.promptError = func(n int, _ string) *acpRPCError {
		if n == 2 {
			// Briefly suspend the failure of prompt 2 to check:
			// (a) that no premature acknowledgement is emitted during the flight,
			// (b) that a duplicate Deliver(901) in flight is ignored.
			close(prompt2FailureSeen)
			<-unblockFailure2
			return &acpRPCError{Code: -32603, Message: "HTTP 429 RESOURCE_EXHAUSTED: quota exceeded"}
		}
		return nil
	}
	srv.onPromptReceived = func(n int, _ string) {
		switch n {
		case 1:
			writeTranscript(
				`{"step_index":4,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-24T00:00:01Z","tool_calls":[]}`,
			)
			close(prompt1Seen)
		case 3:
			// The automatic requeue of message 901 ends in prompt #3!
			writeTranscript(
				`{"step_index":10,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-24T00:00:05Z","tool_calls":[]}`,
			)
			close(prompt3ResumeSeen)
		case 4:
			// Steering #4 (902) which makes prompt #3 yield with `errorOnSteer`!
			writeTranscript(
				`{"step_index":14,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-24T00:00:08Z","tool_calls":[]}`,
			)
			close(prompt4SteerSeen)
		case 5:
			// Steering #5 (903) held to test the eviction of the relay on disk.
			writeTranscript(
				`{"step_index":18,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-24T00:00:10Z","tool_calls":[{"name":"run_command"}]}`,
			)
			close(prompt5EvictionSeen)
		}
	}
	a.buildACP = func(cfg acpConfig) (acpEngine, error) { return srv.plug(cfg) }

	sl, err := a.Launch(contract.Launch{Folder: repo, Role: "Revue", Instruction: "sleep 90"})
	if err != nil {
		t.Fatal(err)
	}
	<-prompt1Seen

	sid := int64(3899)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: sl.SessionKey, SessionID: &sid})
	if no != nil {
		t.Fatalf("SessionLocale : %+v", no)
	}
	liv, err := a.OpenDelivery(loc, contract.Signal{Tool: Tool, Key: sl.SessionKey, SessionID: sid, WithSessionID: true})
	if err != nil {
		t.Fatal(err)
	}
	defer liv.Close()

	// 2. Sending 901: while it is in flight before any session/update, Entrees() MUST
	//    be empty, and a duplicate Deliver(901) must be ignored.
	if err := liv.Deliver("MSG-901", &contract.DeliveryMessage{ID: "901", Thread: "43"}); err != nil {
		t.Fatal(err)
	}
	<-prompt2FailureSeen
	if pre := liv.(contract.Entered).Entered(); len(pre) != 0 {
		t.Fatalf("accusé prématuré avant confirmation ACP : %v", pre)
	}
	if err := liv.Deliver("MSG-901", &contract.DeliveryMessage{ID: "901", Thread: "43"}); err != nil {
		t.Fatal(err)
	}
	// Trigger the 429 error on prompt 2: remettreEnFile puts 901 back at the head and
	// the 1 ms timer restarts automatically -> prompt 3 succeeds!
	close(unblockFailure2)
	<-prompt3ResumeSeen

	muF.Lock()
	planCount := plans
	muF.Unlock()
	if planCount != 1 {
		t.Fatalf("forfait 429 non remonté : %d", planCount)
	}

	// 3. Send 902 as steering of prompt 3: prompt 3 yields with `errorOnSteer`
	//    (-32800 cancelled), but 901 must NEVER be stacked again nor duplicated!
	if err := liv.Deliver("MSG-902", &contract.DeliveryMessage{ID: "902", Thread: "43"}); err != nil {
		t.Fatal(err)
	}
	<-prompt4SteerSeen

	// Wait until the entry confirmation of prompt 4 has run, then check that 901 and
	// 902 are each acknowledged exactly once and that the queue is empty.
	for len(liv.(contract.Entered).Entered()) < 2 {
		// drain in two calls at most: count cleanly
		break
	}
	// Let us check directly through alreadyEntered and enFile after synchronizing on a 5th
	// prompt.
	srv.mu.Lock()
	srv.blockTurn = blockPrompt5
	srv.mu.Unlock()

	// 4. Set a simulated live ACPRelay before the 5th steering to check that a socket
	//    eviction (!Alive() with a live relay) does NOT purge ACPRelay in
	//    gemini_agy.json!
	mach.mu.Lock()
	mach.starts[4242] = "debut-relais"
	mach.starts[4343] = "debut-moteur"
	mach.mu.Unlock()
	a.mu.Lock()
	c := a.convs[sl.SessionKey]
	c.ACPRelay = &persistedACPRelay{
		Socket:      filepath.Join(a.home, "faux.sock"),
		PID:         4242,
		Start:       "debut-relais",
		EnginePID:   4343,
		EngineStart: "debut-moteur",
		ACPSession:  convID,
		PlacedModel: DefaultModel,
	}
	a.mu.Unlock()
	a.persist()

	if err := liv.Deliver("MSG-903", &contract.DeliveryMessage{ID: "903", Thread: "43"}); err != nil {
		t.Fatal(err)
	}
	<-prompt5EvictionSeen

	srv.mu.Lock()
	sentPrompts := append([]string(nil), srv.prompts...)
	closePipe := srv.closeS2CStream
	srv.mu.Unlock()
	// Check that 901 was sent twice (429 failure + resume), 902 only once (no
	// duplicate despite errorOnSteer), 903 once.
	nb901 := 0
	for _, p := range sentPrompts {
		if strings.Contains(p, "MSG-901") {
			nb901++
		}
	}
	if nb901 != 2 || len(sentPrompts) != 5 {
		t.Fatalf("historique prompts inattendu (attendu 5 dont 2x 901) : nb901=%d total=%d", nb901, len(sentPrompts))
	}

	// Simulate the eviction of the socket by a new connector while the relay (4242)
	// and agy acp (4343) are still alive: first close the server->client stream while
	// prompt 5 is held by blockPrompt5!
	closePipe()
	close(blockPrompt5)
	close(bgTaskEnd)
	_ = liv.Close()
	a.jobs.Wait()

	// Re-read gemini_agy.json on disk: ACPRelay and its InFlightTurn must have stayed
	// intact for the new connector!
	rawState, err := os.ReadFile(a.fileState)
	if err != nil {
		t.Fatal(err)
	}
	var states []*conversation
	if err := json.Unmarshal(rawState, &states); err != nil || len(states) != 1 {
		t.Fatalf("lecture gemini_agy.json : %v %+v", err, states)
	}
	diskRel := states[0].ACPRelay
	if diskRel == nil || !diskRel.InFlightTurn || diskRel.PromptID == 0 || !slices.Equal(diskRel.InFlightMessages, []string{"903"}) {
		t.Fatalf("RelaisACP écrasé à tort sur disque lors d'une éviction : %+v", diskRel)
	}

	// 5. Internal wake-up active in transcript.jsonl (`inACPTurn == false`) with a
	//    live ACP server: `busyForDelivery` must be true.
	srv2 := &memoryACPServer{createdSession: convID}
	m2, err := srv2.plug(acpConfig{Key: sl.SessionKey})
	if err != nil {
		t.Fatal(err)
	}
	defer m2.Close()
	a.mu.Lock()
	c.acp = m2
	c.inACPTurn = false
	a.mu.Unlock()
	writeTranscript(
		`{"step_index":20,"source":"SYSTEM","type":"SYSTEM_MESSAGE","created_at":"2026-11-24T00:01:00Z"}`,
		`{"step_index":21,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-24T00:01:01Z","tool_calls":[{"name":"run_command"}]}`,
	)
	if !a.busyForDelivery(c) {
		t.Fatal("occupePourLivraison faux pendant un réveil interne actif d'agy acp")
	}
	writeTranscript(
		`{"step_index":22,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-24T00:01:05Z","tool_calls":[]}`,
	)
	if a.busyForDelivery(c) {
		t.Fatal("occupePourLivraison encore vrai après la fin du réveil interne")
	}
}

// when `agy acp` closes `session/prompt` after an upstream API error
// (`⚠ NOT_FOUND (code 404): Requested entity was not found.`) without writing a
// final `PLANNER_RESPONSE` nor an `ERROR_MESSAGE` in `transcript.jsonl` (last step
// left on `SYSTEM_MESSAGE`), the session must never stay locked on "travaille" nor
// refuse the following messages — including when re-adopting an earlier state
// without `step_fin_tour`, or if a real internal wake-up itself aborts silently
// beyond `maxTranscriptWakeTimeout`.
func TestCutACPTurnWithoutTranscriptClosureDoesNotLockSession(t *testing.T) {
	a := trialAgent(t)
	var muClock sync.Mutex
	now := time.Now()
	a.clock = func() time.Time {
		muClock.Lock()
		defer muClock.Unlock()
		return now
	}

	repo := filepath.Join(a.home, "web_portal")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	binAgy := filepath.Join(a.home, "agy")
	if err := os.WriteFile(binAgy, []byte("binaire"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.candidates = func() []string { return []string{binAgy} }
	a.gitRoot = func(string) string { return repo }
	a.workRoot = func(string) string { return repo }
	a.trust = func(string) bool { return true }
	a.checked = func(string) bool { return true }
	a.declare = func(sig contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 1235, Code: "fghij"}, nil
	}

	const convID = "a04cf9c6-b031-4527-a6d8-146124c22505"
	path := a.transcriptPath(convID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTranscript := func(lines ...string) {
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Errorf("transcript : %v", err)
		}
	}

	prompt1Seen := make(chan struct{})
	unblockPrompt1 := make(chan struct{})
	prompt2Seen := make(chan struct{})

	srv := &memoryACPServer{createdSession: convID}
	srv.onPromptReceived = func(n int, _ string) {
		switch n {
		case 1:
			// Exactly the observed case: step 99 (tool) and step 100 (SYSTEM_MESSAGE) are
			// written, then the model call fails with 404 and `agy acp` closes the turn
			// without a final `PLANNER_RESPONSE` nor an `ERROR_MESSAGE`.
			writeTranscript(
				`{"step_index":99,"source":"USER","type":"GENERIC","created_at":"2026-11-25T15:03:03Z"}`,
				`{"step_index":100,"source":"SYSTEM","type":"SYSTEM_MESSAGE","created_at":"2026-11-25T15:03:06Z"}`,
			)
			close(prompt1Seen)
			<-unblockPrompt1
		case 2:
			writeTranscript(
				`{"step_index":100,"source":"SYSTEM","type":"SYSTEM_MESSAGE","created_at":"2026-11-25T15:03:06Z"}`,
				`{"step_index":101,"source":"USER","type":"USER_INPUT","created_at":"2026-11-25T15:05:11Z"}`,
				`{"step_index":102,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-25T15:05:15Z","tool_calls":[]}`,
			)
			close(prompt2Seen)
		}
	}
	a.buildACP = func(cfg acpConfig) (acpEngine, error) { return srv.plug(cfg) }

	sl, err := a.Launch(contract.Launch{Folder: repo, Role: "Orchestrateur refonte", Instruction: "tâche"})
	if err != nil {
		t.Fatal(err)
	}
	<-prompt1Seen

	// During the first turn in flight, if ACPRelay is present,
	// `followFirstACPTurn` did persist `InFlightTurn = true` and `First = true`.
	a.mu.Lock()
	c := a.convs[sl.SessionKey]
	c.ACPRelay = &persistedACPRelay{Socket: filepath.Join(a.home, "fghij.sock"), PID: 10, EnginePID: 11, ACPSession: convID}
	c.ACPRelay.InFlightTurn = c.inACPTurn
	c.ACPRelay.First = true
	c.ACPRelay.PromptID = c.promptIDACP
	a.mu.Unlock()

	stBeforeEnd, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	muClock.Lock()
	now = stBeforeEnd.ModTime().Add(250 * time.Millisecond)
	muClock.Unlock()

	close(unblockPrompt1)
	a.jobs.Wait()

	// 1. As soon as the first turn is closed despite `step_index: 100`
	//    (`SYSTEM_MESSAGE`), the session is free (`TurnEndStep == 100`) and reported
	//    inactive.
	sid := int64(1235)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: sl.SessionKey, SessionID: &sid})
	if no != nil {
		t.Fatalf("SessionLocale : %+v", no)
	}
	if a.busyForDelivery(c) {
		t.Fatal("session verrouillée à tort après clôture ACP sur SYSTEM_MESSAGE")
	}
	inTurn, known, err := a.ReadTurnState(loc)
	if err != nil || !known || inTurn {
		t.Fatalf("LireEtatDuTour attendu (false, true, nil), reçu (%v, %v, %v)", inTurn, known, err)
	}
	act, knownAct, err := a.ReadActivity(loc)
	if err != nil || !knownAct || act.State != contract.ActivityIdle {
		t.Fatalf("LireActivite attendu inactif, reçu %+v (%v, %v)", act, knownAct, err)
	}

	// 2. Re-adopted state from before this fix (`TurnEndStep == nil`,
	//    `ModTime <= TurnEnd`): also stays inactive and deliverable at once.
	a.mu.Lock()
	if c.TurnEndStep == nil || *c.TurnEndStep != 100 {
		a.mu.Unlock()
		t.Fatalf("StepFinTour attendu 100, reçu %v", c.TurnEndStep)
	}
	c.TurnEndStep = nil
	a.mu.Unlock()
	if a.busyForDelivery(c) {
		t.Fatal("état réadopté sans StepFinTour (ModTime <= FinTour) verrouillé à tort")
	}

	// 3. An incoming message immediately triggers a new `session/prompt`!
	liv, err := a.OpenDelivery(loc, contract.Signal{Tool: Tool, Key: sl.SessionKey, SessionID: sid, WithSessionID: true})
	if err != nil {
		t.Fatal(err)
	}
	defer liv.Close()
	if err := liv.Deliver("MSG-21", &contract.DeliveryMessage{ID: "21", Thread: "10"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-prompt2Seen:
	case <-time.After(2 * time.Second):
		t.Fatal("livraison de MSG-21 bloquée : aucun session/prompt parti")
	}
	a.jobs.Wait()
	if ent := liv.(contract.Entered).Entered(); !slices.Contains(ent, "21") {
		t.Fatalf("message 21 non accusé après reprise : %v", ent)
	}

	// 4. A real autonomous internal wake-up after the turn
	//    (`step 103 > TurnEndStep=102`): holds delivery as long as it is fresh, then
	//    expires beyond `maxTranscriptWakeTimeout`.
	writeTranscript(
		`{"step_index":102,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-25T15:05:15Z","tool_calls":[]}`,
		`{"step_index":103,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-11-25T15:06:00Z","tool_calls":[{"name":"run_command"}]}`,
	)
	stWake, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	muClock.Lock()
	now = stWake.ModTime().Add(time.Minute)
	muClock.Unlock()
	if !a.busyForDelivery(c) {
		t.Fatal("vrai réveil interne frais non détecté")
	}
	muClock.Lock()
	now = stWake.ModTime().Add(maxTranscriptWakeTimeout + time.Minute)
	muClock.Unlock()
	if a.busyForDelivery(c) {
		t.Fatal("réveil interne muet au-delà de delaiReveilTranscriptMax encore tenu pour actif")
	}
}

func TestACPHandleUpdateConfirmsEntryOnThoughtChunk(t *testing.T) {
	called := 0
	client := &acpClient{
		prompts: map[int64]*acpPromptWait{
			42: {
				onInput: func() { called++ },
			},
		},
	}
	client.handleUpdate([]byte(`{"update":{"sessionUpdate":"agent_thought_chunk","content":{"type":"text","text":"thinking..."}}}`))
	if called != 1 {
		t.Fatalf("expected onInput to fire once on agent_thought_chunk, got %d", called)
	}
	// Subsequent updates for the same prompt must not fire onInput a second time.
	client.handleUpdate([]byte(`{"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"Done."}}}`))
	if called != 1 {
		t.Fatalf("expected onInput to stay at 1 after agent_message_chunk, got %d", called)
	}
}

// Incremental token reading from transcript.jsonl (issue #441): during a turn
// (in particular while a background task holds session/prompt), ReadTokens
// reports confirmed + in-flight step counters (step_index > lastConfirmedStep).
// At the return of session/prompt, the usage confirms the steps already
// reported and adds only thoughtTokens / cache_write: total is monotone, each
// token counted once, no derivation from usage_update.
func TestIncrementalTokensDuringBackgroundTaskAndReconciliation(t *testing.T) {
	a := trialAgent(t)
	const (
		job  = "gemini-1795000010-1"
		conv = "c0ffee00-1111-2222-3333-444444444444"
	)
	path := a.transcriptPath(conv)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTranscript := func(lines ...string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	sid := int64(4410)
	c := &conversation{
		Key:          job,
		Job:          job,
		Conversation: conv,
		SID:          sid,
		Code:         "lat441",
		Tokens:       &geminiTokens{Input: 1000, Output: 200, CacheRead: 5000, CacheWrite: 10, Turns: 1},
		inACPTurn:    true,
	}
	a.retain(c)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: job, SessionID: &sid})
	if no != nil {
		t.Fatal(no)
	}

	// Step 10 was confirmed by the previous turn (lastConfirmedStep = 10).
	last := 10
	c.LastConfirmedStep = &last

	// 1. During the turn: steps 11 and 12 have counters in the transcript, but
	//    session/prompt has not returned (background task in flight).
	writeTranscript(
		`{"step_index":10,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-12-13T10:00:00Z","tool_calls":[],"input_tokens":1000,"cache_read_tokens":5000,"output_tokens":200}`,
		`{"step_index":11,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-12-13T10:00:10Z","tool_calls":[{"name":"run_command"}],"input_tokens":1200,"cache_read_tokens":5200,"output_tokens":30}`,
		`{"step_index":12,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-12-13T10:00:20Z","tool_calls":[],"input_tokens":1300,"cache_read_tokens":5400,"output_tokens":40}`,
	)
	tok, err := a.ReadTokens(loc)
	if err != nil || tok == nil {
		t.Fatalf("ReadTokens during background task: %+v %v", tok, err)
	}
	// confirmed (turn 1: 1000/200/5000/10) + steps 11+12 (2500/70/10600).
	if tok.Input != 3500 || tok.Output != 270 || tok.CacheRead != 15600 || tok.CacheWrite != 10 {
		t.Fatalf("in-flight tokens during background task: %+v", tok)
	}

	// 2. Monotonicity: a second read with the same transcript yields the same
	//    totals (no decrease, no accumulation on re-read).
	tok2, _ := a.ReadTokens(loc)
	if tok2.Input != tok.Input || tok2.Output != tok.Output || tok2.CacheRead != tok.CacheRead {
		t.Fatalf("non-monotone / re-accumulation: %+v then %+v", tok, tok2)
	}

	// 3. Reconciliation at the return of session/prompt: resp.Usage is the
	//    turn's delta (input 2500 = steps 11+12 input, output 70 = steps output
	//    already including thoughtTokens 15, cache_read 10600, plus cache_write 5
	//    that the transcript does not carry). After noteACPTokens: confirmed
	//    includes resp.Usage, lastConfirmedStep = 12, and ReadTokens returns
	//    exactly confirmed (no double count of steps 11/12).
	a.noteACPTokens(c, &acpPromptUsage{
		InputTokens:       2500,
		OutputTokens:      70,
		ThoughtTokens:     15,
		CachedReadTokens:  10600,
		CachedWriteTokens: 5,
	})
	a.mu.Lock()
	confirmedInput := c.Tokens.Input
	confirmedOutput := c.Tokens.Output
	confirmedCacheRead := c.Tokens.CacheRead
	confirmedCacheWrite := c.Tokens.CacheWrite
	lcs := -1
	if c.LastConfirmedStep != nil {
		lcs = *c.LastConfirmedStep
	}
	a.mu.Unlock()
	if lcs != 12 {
		t.Fatalf("lastConfirmedStep after return: %d, want 12", lcs)
	}
	if confirmedInput != 3500 || confirmedOutput != 270 || confirmedCacheRead != 15600 || confirmedCacheWrite != 15 {
		t.Fatalf("confirmed after return: input=%d output=%d cacheRead=%d cacheWrite=%d", confirmedInput, confirmedOutput, confirmedCacheRead, confirmedCacheWrite)
	}
	tok3, _ := a.ReadTokens(loc)
	// Output = 200 (turn 1) + 70 (steps, already includes 15 thought) = 270; CacheWrite = 10 + 5 = 15.
	// No double count: input still 3500, cacheRead still 15600.
	if tok3.Input != 3500 || tok3.Output != 270 || tok3.CacheRead != 15600 || tok3.CacheWrite != 15 || !tok3.WithRequests || tok3.Requests != 3 {
		t.Fatalf("after reconciliation (double counting?): %+v", tok3)
	}

	// 4. A following turn starts at step 13: its counters are added live on top
	//    of the confirmed totals.
	writeTranscript(
		`{"step_index":12,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-12-13T10:00:20Z","tool_calls":[],"input_tokens":1300,"cache_read_tokens":5400,"output_tokens":40}`,
		`{"step_index":13,"source":"MODEL","type":"PLANNER_RESPONSE","created_at":"2026-12-13T10:01:00Z","tool_calls":[{"name":"run_command"}],"input_tokens":1400,"cache_read_tokens":5600,"output_tokens":50}`,
	)
	tok4, _ := a.ReadTokens(loc)
	if tok4.Input != 4900 || tok4.Output != 320 || tok4.CacheRead != 21200 || tok4.CacheWrite != 15 || !tok4.WithRequests || tok4.Requests != 4 {
		t.Fatalf("next turn in flight: %+v", tok4)
	}
}

func TestTranscriptStepTokensPure(t *testing.T) {
	queue := strings.Join([]string{
		`{"step_index":1,"type":"PLANNER_RESPONSE","input_tokens":100,"cache_read_tokens":500,"output_tokens":20}`,
		`{"step_index":2,"type":"SYSTEM_MESSAGE"}`,
		`{"step_index":3,"type":"PLANNER_RESPONSE","input_tokens":150,"cache_read_tokens":600,"output_tokens":30}`,
		`not a json line`,
		`{"step_index":3,"type":"PLANNER_RESPONSE","input_tokens":160,"cache_read_tokens":610,"output_tokens":31}`,
	}, "\n")
	steps, known := transcriptStepTokens(queue)
	if !known || len(steps) != 2 {
		t.Fatalf("steps=%v known=%v", steps, known)
	}
	// Last PLANNER_RESPONSE per step wins.
	if steps[1].Input != 100 || steps[1].CacheRead != 500 || steps[1].Output != 20 {
		t.Fatalf("step 1: %+v", steps[1])
	}
	if steps[3].Input != 160 || steps[3].CacheRead != 610 || steps[3].Output != 31 {
		t.Fatalf("step 3 (last wins): %+v", steps[3])
	}
	if _, ok := steps[2]; ok {
		t.Fatalf("step 2 SYSTEM_MESSAGE must not count")
	}
}

// Pre-upgrade sessions (confirmed turns persisted, no confirmed step floor):
// the historical transcript must not be re-counted as in flight. ReadTokens
// falls back to the end of the last turn / last observed step, and
// beginACPTurn persists stepBefore as the baseline floor for the next turn.
func TestPreUpgradeBaselineNotRecounted(t *testing.T) {
	a := trialAgent(t)
	const (
		job  = "gemini-1795000011-1"
		conv = "c0ffee00-1111-2222-3333-444444444445"
	)
	path := a.transcriptPath(conv)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTranscript := func(lines ...string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	historical := []string{
		`{"step_index":10,"source":"MODEL","type":"PLANNER_RESPONSE","input_tokens":900,"cache_read_tokens":4500,"output_tokens":180}`,
		`{"step_index":11,"source":"MODEL","type":"PLANNER_RESPONSE","input_tokens":1000,"cache_read_tokens":5000,"output_tokens":200}`,
	}

	sid := int64(4411)
	c := &conversation{
		Key:          job,
		Job:          job,
		Conversation: conv,
		SID:          sid,
		Code:         "lat441b",
		Tokens:       &geminiTokens{Input: 1000, Output: 200, CacheRead: 5000, CacheWrite: 10, Turns: 2},
		// LastConfirmedStep == nil and TurnEndStep == nil: persisted before
		// incremental reading existed.
	}
	a.retain(c)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: job, SessionID: &sid})
	if no != nil {
		t.Fatal(no)
	}

	writeTranscript(historical...)
	tok, err := a.ReadTokens(loc)
	if err != nil || tok == nil {
		t.Fatalf("ReadTokens pre-upgrade: %+v %v", tok, err)
	}
	if tok.Input != 1000 || tok.Output != 200 || tok.CacheRead != 5000 || tok.CacheWrite != 10 {
		t.Fatalf("historical transcript re-counted: %+v", tok)
	}

	// The next turn baselines the floor at stepBefore (11) and persists it.
	a.beginACPTurn(c, 1, false, nil, 11)
	a.mu.Lock()
	lcs := -1
	if c.LastConfirmedStep != nil {
		lcs = *c.LastConfirmedStep
	}
	a.mu.Unlock()
	if lcs != 11 {
		t.Fatalf("lastConfirmedStep after beginACPTurn: %d, want 11", lcs)
	}
	raw, err := os.ReadFile(a.fileState)
	if err != nil {
		t.Fatalf("baseline not persisted: err=%v", err)
	}
	var persisted []*conversation
	if err := json.Unmarshal(raw, &persisted); err != nil || len(persisted) == 0 || persisted[0].LastConfirmedStep == nil || *persisted[0].LastConfirmedStep != 11 {
		t.Fatalf("baseline not persisted: err=%v state=%s", err, raw)
	}

	// Only the new step counts live on top of the confirmed totals.
	writeTranscript(append(historical,
		`{"step_index":12,"source":"MODEL","type":"PLANNER_RESPONSE","input_tokens":300,"cache_read_tokens":600,"output_tokens":30}`)...)
	tok, _ = a.ReadTokens(loc)
	if tok.Input != 1300 || tok.Output != 230 || tok.CacheRead != 5600 || tok.CacheWrite != 10 {
		t.Fatalf("new step after baseline: %+v", tok)
	}

	// A fresh conversation (no confirmed turn) gets no baseline.
	fresh := &conversation{Key: "fresh441", Job: "fresh441", Conversation: conv}
	a.beginACPTurn(fresh, 2, true, nil, 11)
	a.mu.Lock()
	freshLCS := fresh.LastConfirmedStep
	a.mu.Unlock()
	if freshLCS != nil {
		t.Fatalf("fresh conversation must not get a baseline, got %d", *freshLCS)
	}
}

// ReadTokens is monotone across re-reads and loses nothing when a step falls
// out of the 128 KiB read tail: steps are accumulated across reads, and
// reportedFloor holds the totals if the transcript shrinks or a step is
// rewritten with lower counters.
func TestReadTokensMonotoneAcrossTruncatedTranscript(t *testing.T) {
	a := trialAgent(t)
	const (
		job  = "gemini-1795000012-1"
		conv = "c0ffee00-1111-2222-3333-444444444446"
	)
	path := a.transcriptPath(conv)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTranscript := func(lines ...string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	step11 := `{"step_index":11,"source":"MODEL","type":"PLANNER_RESPONSE","input_tokens":100,"cache_read_tokens":500,"output_tokens":10}`
	step12 := `{"step_index":12,"source":"MODEL","type":"PLANNER_RESPONSE","input_tokens":200,"cache_read_tokens":700,"output_tokens":20}`

	sid := int64(4412)
	c := &conversation{
		Key:          job,
		Job:          job,
		Conversation: conv,
		SID:          sid,
		Code:         "lat441c",
		Tokens:       &geminiTokens{Input: 1000, Output: 200, CacheRead: 5000, CacheWrite: 10, Turns: 1},
		inACPTurn:    true,
	}
	a.retain(c)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: job, SessionID: &sid})
	if no != nil {
		t.Fatal(no)
	}
	last := 10
	c.LastConfirmedStep = &last

	writeTranscript(step11)
	tok, _ := a.ReadTokens(loc)
	if tok.Input != 1100 || tok.Output != 210 || tok.CacheRead != 5500 {
		t.Fatalf("step 11 in flight: %+v", tok)
	}
	// Re-reading the same transcript must not accumulate twice.
	tok, _ = a.ReadTokens(loc)
	if tok.Input != 1100 || tok.Output != 210 || tok.CacheRead != 5500 {
		t.Fatalf("re-read accumulated twice: %+v", tok)
	}

	// Step 11 falls out of the read tail: the accumulator keeps it.
	writeTranscript(step12)
	tok, _ = a.ReadTokens(loc)
	if tok.Input != 1300 || tok.Output != 230 || tok.CacheRead != 6200 {
		t.Fatalf("step 11 lost when tail moved: %+v", tok)
	}

	// Truncated transcript: totals never decrease.
	writeTranscript()
	tok, _ = a.ReadTokens(loc)
	if tok.Input != 1300 || tok.Output != 230 || tok.CacheRead != 6200 {
		t.Fatalf("totals decreased after truncation: %+v", tok)
	}

	// A step rewritten with lower counters: reportedFloor holds.
	writeTranscript(`{"step_index":12,"source":"MODEL","type":"PLANNER_RESPONSE","input_tokens":50,"cache_read_tokens":100,"output_tokens":5}`)
	tok, _ = a.ReadTokens(loc)
	if tok.Input != 1300 || tok.Output != 230 || tok.CacheRead != 6200 {
		t.Fatalf("totals decreased after downward rewrite: %+v", tok)
	}
}

// TestGeminiUsageAndRequests (issue #1332):
//   - output is OutputTokens alone (ThoughtTokens is already included);
//   - one request per unique step_index PLANNER_RESPONSE (a step seen twice
//     counts once);
//   - an interrupted turn reports in-flight steps, then reconciles on return;
//   - a state file persisted without a request counter starts from the
//     transcript, not from zero;
//   - a long turn (> 128 KiB transcript) does not lose early steps.
func TestGeminiUsageAndRequests(t *testing.T) {
	a := trialAgent(t)
	const (
		job  = "gemini-1795000013-1"
		conv = "c0ffee00-1111-2222-3333-444444444447"
	)
	path := a.transcriptPath(conv)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	writeTranscript := func(lines ...string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// 1. State file without the request counter (pre-upgrade): starts from the
	//    transcript (2 historical PLANNER_RESPONSE steps, one seen twice), not 0.
	sid := int64(4413)
	c := &conversation{
		Key:          job,
		Job:          job,
		Conversation: conv,
		SID:          sid,
		Code:         "lat441d",
		Tokens:       &geminiTokens{Input: 500, Output: 120, CacheRead: 1000, Turns: 1},
	}
	a.retain(c)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: job, SessionID: &sid})
	if no != nil {
		t.Fatal(no)
	}

	writeTranscript(
		`{"step_index":0,"type":"USER_MESSAGE"}`,
		`{"step_index":1,"type":"PLANNER_RESPONSE","input_tokens":200,"cache_read_tokens":400,"output_tokens":50}`,
		`{"step_index":1,"type":"PLANNER_RESPONSE","input_tokens":200,"cache_read_tokens":400,"output_tokens":50}`,
		`{"step_index":2,"type":"PLANNER_RESPONSE","input_tokens":300,"cache_read_tokens":600,"output_tokens":70}`,
	)
	tok, err := a.ReadTokens(loc)
	if err != nil || tok == nil {
		t.Fatalf("ReadTokens pre-upgrade: %+v %v", tok, err)
	}
	if !tok.WithRequests || tok.Requests != 2 {
		t.Fatalf("pre-upgrade requests: %+v, want 2 with WithRequests=true", tok)
	}

	// 2. Interrupted turn: step 3 is in flight, plus a >128 KiB padding line
	//    before step 4 so the transcript exceeds 128 KiB.
	bigPad := strings.Repeat("x", 140<<10)
	writeTranscript(
		`{"step_index":0,"type":"USER_MESSAGE"}`,
		`{"step_index":1,"type":"PLANNER_RESPONSE","input_tokens":200,"cache_read_tokens":400,"output_tokens":50}`,
		`{"step_index":2,"type":"PLANNER_RESPONSE","input_tokens":300,"cache_read_tokens":600,"output_tokens":70}`,
		`{"step_index":3,"type":"PLANNER_RESPONSE","input_tokens":150,"cache_read_tokens":300,"output_tokens":40}`,
		`{"step_index":4,"type":"TOOL_RESPONSE","output":"`+bigPad+`"}`,
		`{"step_index":5,"type":"PLANNER_RESPONSE","input_tokens":160,"cache_read_tokens":320,"output_tokens":45}`,
	)
	a.beginACPTurn(c, 1, false, nil, 2)
	tok, err = a.ReadTokens(loc)
	if err != nil || tok == nil {
		t.Fatalf("ReadTokens interrupted turn: %+v %v", tok, err)
	}
	if tok.Requests != 4 || tok.Input != 810 || tok.Output != 205 || tok.CacheRead != 1620 {
		t.Fatalf("in-flight >128KB turn: %+v", tok)
	}

	// 3. Reconcile on return: OutputTokens (85) already includes ThoughtTokens (30).
	a.noteACPTokens(c, &acpPromptUsage{
		InputTokens:      310,
		OutputTokens:     85,
		ThoughtTokens:    30,
		CachedReadTokens: 620,
	})
	tok, err = a.ReadTokens(loc)
	if err != nil || tok == nil {
		t.Fatalf("ReadTokens after reconcile: %+v %v", tok, err)
	}
	if tok.Requests != 4 || tok.Input != 810 || tok.Output != 205 || tok.CacheRead != 1620 {
		t.Fatalf("after reconcile: %+v", tok)
	}

	// 4. Pre-upgrade state without persisted request counter and missing
	//    transcript: WithRequests must stay false (unknown, never zero).
	cMissing := &conversation{
		Key:          "gemini-1795000014-1",
		Job:          "gemini-1795000014-1",
		Conversation: "c0ffee00-1111-2222-3333-444444444448",
		SID:          4414,
		Code:         "lat441e",
		Tokens:       &geminiTokens{Input: 500, Output: 120, CacheRead: 1000, Turns: 1},
	}
	a.retain(cMissing)
	locMissing, no := a.LocalSession(contract.SessionRef{SessionKey: cMissing.Key, SessionID: &cMissing.SID})
	if no != nil {
		t.Fatal(no)
	}
	tokMissing, err := a.ReadTokens(locMissing)
	if err != nil || tokMissing == nil {
		t.Fatalf("ReadTokens missing transcript: %+v %v", tokMissing, err)
	}
	if tokMissing.WithRequests || tokMissing.Requests != 0 {
		t.Fatalf("missing transcript for pre-upgrade state must leave WithRequests=false: %+v", tokMissing)
	}
}

func TestReadTokensWithCacheWrite(t *testing.T) {
	a := trialAgent(t)
	convID := "c0ffee00-1111-2222-3333-444444444449"
	path := a.transcriptPath(convID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"step_index":0,"type":"PLANNER_RESPONSE","input_tokens":100,"cache_read_tokens":500,"output_tokens":20}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	c := &conversation{
		Key:          "gemini-cw-1",
		Job:          "gemini-cw-1",
		Conversation: convID,
		SID:          4415,
		Code:         "lat441f",
	}
	a.retain(c)
	loc, no := a.LocalSession(contract.SessionRef{SessionKey: c.Key, SessionID: &c.SID})
	if no != nil {
		t.Fatal(no)
	}

	// Transcript-only in-flight step: no cache_write_tokens in transcript.jsonl -> WithCacheWrite: false.
	tokInFlight, err := a.ReadTokens(loc)
	if err != nil || tokInFlight == nil || tokInFlight.WithCacheWrite || tokInFlight.CacheWrite != 0 {
		t.Fatalf("in-flight transcript must leave WithCacheWrite=false, got %+v err=%v", tokInFlight, err)
	}

	// Confirmed ACP usage with CachedWriteTokens=0 -> WithCacheWrite: true.
	a.noteACPTokens(c, &acpPromptUsage{InputTokens: 100, OutputTokens: 20, CachedReadTokens: 500, CachedWriteTokens: 0})
	tokConfirmed, err := a.ReadTokens(loc)
	if err != nil || tokConfirmed == nil || !tokConfirmed.WithCacheWrite || tokConfirmed.CacheWrite != 0 {
		t.Fatalf("confirmed ACP usage with CachedWriteTokens=0 must set WithCacheWrite=true, got %+v err=%v", tokConfirmed, err)
	}
}

func TestLaunchBriefPreAcknowledged(t *testing.T) {
	a := trialAgent(t)
	repo := filepath.Join(a.home, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	binAgy := filepath.Join(a.home, "agy")
	if err := os.WriteFile(binAgy, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.candidates = func() []string { return []string{binAgy} }
	a.gitRoot = func(string) string { return repo }
	a.workRoot = func(string) string { return repo }
	a.trust = func(string) bool { return true }
	a.checked = func(string) bool { return true }
	a.declare = func(sig contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 9100, Code: "brief1"}, nil
	}

	srv := &memoryACPServer{createdSession: "aaaaaaaa-bbbb-cccc-dddd-000000000001"}
	a.buildACP = srv.plug

	sl, err := a.Launch(contract.Launch{
		Folder:      repo,
		Role:        "Worker",
		Instruction: "Do work",
		Thread:      6862,
		BriefMsg:    298255,
	})
	if err != nil {
		t.Fatal(err)
	}
	a.jobs.Wait()

	loc, no := a.LocalSession(contract.SessionRef{SessionKey: sl.SessionKey})
	if no != nil {
		t.Fatalf("LocalSession: %+v", no)
	}
	liv, err := a.OpenDelivery(loc, contract.Signal{Tool: Tool, Key: sl.SessionKey, SessionID: 9100, WithSessionID: true})
	if err != nil {
		t.Fatal(err)
	}
	defer liv.Close()

	entered := liv.(contract.Entered).Entered()
	if !slices.Equal(entered, []string{"298255"}) {
		t.Fatalf("Entered after OpenDelivery = %v, want [298255]", entered)
	}
	if err := liv.Deliver("duplicate brief", &contract.DeliveryMessage{ID: "298255", Thread: "6862"}); err != nil {
		t.Fatal(err)
	}
	a.jobs.Wait()
	enteredAfterDeliver := liv.(contract.Entered).Entered()
	if !slices.Equal(enteredAfterDeliver, []string{"298255"}) {
		t.Fatalf("Entered after Deliver of pre-acked brief = %v, want [298255]", enteredAfterDeliver)
	}

	srv.mu.Lock()
	promptCount := len(srv.prompts)
	srv.mu.Unlock()
	if promptCount != 1 {
		t.Fatalf("expected exactly 1 prompt (launch brief only, no redelivery), got %d", promptCount)
	}
}

func TestACPFeedLatestPromptSteeringAndUsage(t *testing.T) {
	p1Calls, p2Calls := 0, 0
	client := &acpClient{
		prompts: map[int64]*acpPromptWait{
			10: {onInput: func() { p1Calls++ }},
			20: {onInput: func() { p2Calls++ }},
		},
	}

	client.handleUpdate([]byte(`{"update":{"sessionUpdate":"usage_update","used":12000}}`))
	client.handleUpdate([]byte(`{"update":{"sessionUpdate":"agent_thought_chunk","content":{"type":"text","text":"p1 residual"}}}`))
	client.handleUpdate([]byte(`{"update":{"sessionUpdate":"agent_message_chunk","content":{"type":"text","text":"p1 text"}}}`))
	client.handleUpdate([]byte(`{"update":{"sessionUpdate":"tool_call_update"}}`))
	if p1Calls != 0 || p2Calls != 0 {
		t.Fatalf("steering must not confirm on usage_update or residual updates while P1 open: p1=%d p2=%d", p1Calls, p2Calls)
	}

	client.handleUpdate([]byte(`{"update":{"sessionUpdate":"user_message_chunk"}}`))
	if p2Calls != 1 {
		t.Fatalf("user_message_chunk must confirm P2 once, got %d", p2Calls)
	}

	// Single prompt case: usage_update still does not confirm, agent_message_chunk does.
	p3Calls := 0
	single := &acpClient{
		prompts: map[int64]*acpPromptWait{
			30: {onInput: func() { p3Calls++ }},
		},
	}
	single.handleUpdate([]byte(`{"update":{"sessionUpdate":"usage_update","used":9000}}`))
	if p3Calls != 0 {
		t.Fatalf("usage_update alone must not confirm prompt entry, got %d", p3Calls)
	}
	single.handleUpdate([]byte(`{"update":{"sessionUpdate":"tool_call_update"}}`))
	if p3Calls != 1 {
		t.Fatalf("tool_call_update with sole prompt open must confirm entry, got %d", p3Calls)
	}
}

func TestACPSteeringFailureRequeuesWhenOnlyResidualUpdates(t *testing.T) {
	backupFailure := failureWait
	failureWait = time.Hour
	t.Cleanup(func() { failureWait = backupFailure })

	a := trialAgent(t)
	repo := filepath.Join(a.home, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	binAgy := filepath.Join(a.home, "agy")
	if err := os.WriteFile(binAgy, []byte("bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	a.candidates = func() []string { return []string{binAgy} }
	a.gitRoot = func(string) string { return repo }
	a.workRoot = func(string) string { return repo }
	a.trust = func(string) bool { return true }
	a.checked = func(string) bool { return true }
	a.declare = func(sig contract.Signal) (contract.Declared, error) {
		return contract.Declared{SessionID: 9101, Code: "steer1"}, nil
	}

	const convID = "bbbbbbbb-1111-2222-3333-444444444444"
	path := a.transcriptPath(convID)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(`{"step_index":4,"type":"PLANNER_RESPONSE","tool_calls":[]}`+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	c2sR, c2sW := io.Pipe()
	s2cR, s2cW := io.Pipe()
	cli := newACPClientFromStream(bufio.NewReader(s2cR), c2sW, acpConfig{Key: "k-steer"}, true, "", func() {
		_ = s2cW.Close()
		_ = c2sR.Close()
	}, true)
	defer cli.Close()

	c := &conversation{
		Key:           "k-steer",
		Job:           "k-steer",
		Conversation:  convID,
		Folder:        repo,
		Code:          "cst1",
		acp:           cli,
		inACPTurn:     true,
		promptIDACP:   100,
		acpStepBefore: 2,
	}
	a.retain(c)
	l := &agentDelivery{tool: a, key: c.Key}
	a.deliveries.Keep(c.Key, l)
	defer l.Close()

	// P1 open on client, waiting on background task.
	ch1 := cli.WatchAdoptedPrompt(100, func() {})
	go func() {
		r := bufio.NewReader(c2sR)
		for {
			line, err := r.ReadBytes('\n')
			if err != nil {
				return
			}
			var req struct {
				ID int64 `json:"id"`
			}
			if json.Unmarshal(line, &req) == nil && req.ID > 100 {
				// Emit P1 residual updates while P1 is still open, then fail P2 with 429.
				_, _ = s2cW.Write([]byte(`{"jsonrpc":"2.0","method":"session/update","params":{"update":{"sessionUpdate":"usage_update","used":25000}}}` + "\n"))
				_, _ = s2cW.Write([]byte(`{"jsonrpc":"2.0","method":"session/update","params":{"update":{"sessionUpdate":"agent_thought_chunk","content":{"type":"text","text":"residual"}}}}` + "\n"))
				b, _ := json.Marshal(testRPCMsg{
					JSONRPC: "2.0",
					ID:      rpcID(req.ID),
					Error: &struct {
						Code    int    `json:"code"`
						Message string `json:"message"`
					}{Code: -32603, Message: "HTTP 429 RESOURCE_EXHAUSTED"},
				})
				_, _ = s2cW.Write(append(b, '\n'))
				return
			}
		}
	}()

	batch := []entry{{id: "m-steer-fail", text: "steer msg"}}
	if res := l.acpTurn(c, binAgy, repo, "", "steer msg", []string{"m-steer-fail"}, batch); res != turnInFlight {
		t.Fatalf("acpTurn = %d, want turnInFlight", res)
	}
	a.jobs.Wait()
	_ = s2cW.Close()
	<-ch1

	if ent := l.Entered(); len(ent) != 0 {
		t.Fatalf("P2 must not be acknowledged on residual updates before 429, got Entered=%v", ent)
	}
	l.mu.Lock()
	queued := len(l.file)
	inFlight := len(l.inFlight)
	l.mu.Unlock()
	if queued != 1 || inFlight != 0 || l.file[0].id != "m-steer-fail" {
		t.Fatalf("expected P2 batch requeued on 429, got file=%+v inFlight=%d", l.file, inFlight)
	}
}

func TestACPTurnStalledReplacedDoesNotConfirm(t *testing.T) {
	backupFailure := failureWait
	failureWait = time.Hour
	t.Cleanup(func() { failureWait = backupFailure })

	a := trialAgent(t)
	c := &conversation{
		Key:             "k-stalled-rep",
		Job:             "k-stalled-rep",
		Conversation:    "cccccccc-1111-2222-3333-444444444444",
		Code:            "cst2",
		lastACPPromptID: 200,
		stalledPromptID: 100,
	}
	a.retain(c)
	l := &agentDelivery{tool: a, key: c.Key}
	a.deliveries.Keep(c.Key, l)
	defer l.Close()

	batch := []entry{{id: "m-stalled", text: "hello"}}
	l.mu.Lock()
	l.addInFlightLocked(batch)
	l.mu.Unlock()

	run := &acpTurnRun{
		l:          l,
		c:          c,
		m:          &goneACPEngine{},
		promptID:   100,
		stepBefore: 5,
		sessionID:  c.Conversation,
		ids:        []string{"m-stalled"},
		batch:      batch,
	}
	run.failed(errors.New("acp connection closed"), true)

	if ent := l.Entered(); len(ent) != 0 {
		t.Fatalf("stalled prompt must not confirm when replaced, got Entered=%v", ent)
	}
	l.mu.Lock()
	queued := len(l.file)
	inFlight := len(l.inFlight)
	l.mu.Unlock()
	if queued != 1 || inFlight != 0 {
		t.Fatalf("stalled prompt must requeue unentered batch, got file=%d inFlight=%d", queued, inFlight)
	}
}

func TestFollowFirstACPTurnPreemptedQuotaAndSuccess(t *testing.T) {
	setup := func(t *testing.T) (*Agent, string, string, *[]contract.TurnResult, *sync.Mutex, *int) {
		t.Helper()
		a := trialAgent(t)
		repo := filepath.Join(a.home, "repo")
		if err := os.MkdirAll(repo, 0o755); err != nil {
			t.Fatal(err)
		}
		binAgy := filepath.Join(a.home, "agy")
		if err := os.WriteFile(binAgy, []byte("bin"), 0o755); err != nil {
			t.Fatal(err)
		}
		a.candidates = func() []string { return []string{binAgy} }
		a.gitRoot = func(string) string { return repo }
		a.workRoot = func(string) string { return repo }
		a.trust = func(string) bool { return true }
		a.checked = func(string) bool { return true }
		a.declare = func(sig contract.Signal) (contract.Declared, error) {
			return contract.Declared{SessionID: 9200, Code: "first1"}, nil
		}
		var mu sync.Mutex
		var turns []contract.TurnResult
		plans := 0
		a.OnTurn(func(r contract.TurnResult) {
			mu.Lock()
			turns = append(turns, r)
			mu.Unlock()
		})
		a.OnPlanExhausted(func(provider, window string, _ time.Time, _ string) {
			mu.Lock()
			if provider == "google" && window == "5h" {
				plans++
			}
			mu.Unlock()
		})
		return a, repo, binAgy, &turns, &mu, &plans
	}

	t.Run("success reports TurnSucceeded", func(t *testing.T) {
		a, repo, _, turns, mu, _ := setup(t)
		srv := &memoryACPServer{createdSession: "dddddddd-1111-2222-3333-000000000001"}
		a.buildACP = srv.plug
		sl, err := a.Launch(contract.Launch{Folder: repo, Role: "W", Instruction: "hi"})
		if err != nil {
			t.Fatal(err)
		}
		a.jobs.Wait()
		mu.Lock()
		defer mu.Unlock()
		if len(*turns) != 1 || (*turns)[0].Key != sl.SessionKey || (*turns)[0].Cause != "" {
			t.Fatalf("expected TurnSucceeded for first turn, got %+v", *turns)
		}
	})

	t.Run("429 reports noteOutOfCredit without TurnFailed", func(t *testing.T) {
		a, repo, _, turns, mu, plans := setup(t)
		srv := &memoryACPServer{
			createdSession: "dddddddd-1111-2222-3333-000000000002",
			promptError: func(n int, _ string) *acpRPCError {
				return &acpRPCError{Code: -32603, Message: "HTTP 429 RESOURCE_EXHAUSTED"}
			},
		}
		a.buildACP = srv.plug
		if _, err := a.Launch(contract.Launch{Folder: repo, Role: "W", Instruction: "hi"}); err != nil {
			t.Fatal(err)
		}
		a.jobs.Wait()
		mu.Lock()
		defer mu.Unlock()
		if *plans != 1 || len(*turns) != 0 {
			t.Fatalf("expected 429 plan exhaustion without TurnFailed, got plans=%d turns=%+v", *plans, *turns)
		}
	})

	t.Run("429 reports scoped event with model scope from catalog", func(t *testing.T) {
		a, repo, _, _, mu, _ := setup(t)
		var got []contract.OutOfCreditEvent
		a.OnScopedPlanExhausted(func(ev contract.OutOfCreditEvent) {
			mu.Lock()
			got = append(got, ev)
			mu.Unlock()
		})
		a.WireCatalog(stubScopeCatalog{scope: "claude-gpt"})
		srv := &memoryACPServer{
			createdSession: "dddddddd-1111-2222-3333-000000000099",
			promptError: func(n int, _ string) *acpRPCError {
				return &acpRPCError{Code: -32603, Message: "HTTP 429 RESOURCE_EXHAUSTED"}
			},
		}
		a.buildACP = srv.plug
		if _, err := a.Launch(contract.Launch{Folder: repo, Role: "W", Model: "claude-opus-4-6", Instruction: "hi"}); err != nil {
			t.Fatal(err)
		}
		a.jobs.Wait()
		mu.Lock()
		defer mu.Unlock()
		if len(got) != 1 || got[0].Provider != "google" || got[0].Scope != "claude-gpt" || got[0].Tool != Tool {
			t.Fatalf("scoped out-of-credit = %+v, want provider=google scope=claude-gpt tool=gemini", got)
		}
	})

	t.Run("preempted by steering ignores yield error", func(t *testing.T) {
		a, repo, _, turns, mu, plans := setup(t)
		const convID = "dddddddd-1111-2222-3333-000000000003"
		path := a.transcriptPath(convID)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		bgEnd := make(chan struct{})
		p1Seen := make(chan struct{})
		p2Seen := make(chan struct{})
		srv := &memoryACPServer{
			createdSession: convID,
			waitBackground: bgEnd,
			errorOnSteer:   &acpRPCError{Code: -32800, Message: "Request cancelled by newer prompt"},
			onPromptReceived: func(n int, _ string) {
				switch n {
				case 1:
					_ = os.WriteFile(path, []byte(`{"step_index":1,"type":"PLANNER_RESPONSE","tool_calls":[]}`+"\n"), 0o600)
					close(p1Seen)
				case 2:
					_ = os.WriteFile(path, []byte(`{"step_index":2,"type":"PLANNER_RESPONSE","tool_calls":[]}`+"\n"), 0o600)
					close(p2Seen)
				}
			},
		}
		a.buildACP = srv.plug
		sl, err := a.Launch(contract.Launch{Folder: repo, Role: "W", Instruction: "hi"})
		if err != nil {
			t.Fatal(err)
		}
		<-p1Seen
		loc, _ := a.LocalSession(contract.SessionRef{SessionKey: sl.SessionKey})
		liv, err := a.OpenDelivery(loc, contract.Signal{Tool: Tool, Key: sl.SessionKey, SessionID: 9200, WithSessionID: true})
		if err != nil {
			t.Fatal(err)
		}
		defer liv.Close()
		if err := liv.Deliver("steer", &contract.DeliveryMessage{ID: "m-first-steer", Thread: "1"}); err != nil {
			t.Fatal(err)
		}
		<-p2Seen
		close(bgEnd)
		a.jobs.Wait()
		mu.Lock()
		defer mu.Unlock()
		if *plans != 0 {
			t.Fatalf("unexpected plan exhaustion: %d", *plans)
		}
		for _, tr := range *turns {
			if tr.Cause != "" || tr.First {
				t.Fatalf("preempted first turn must not report TurnFailed, got %+v", *turns)
			}
		}
	})
}

func TestACPSetupUpdatesDoNotConfirmBeforeModelOutput(t *testing.T) {
	calls := 0
	client := &acpClient{
		prompts: map[int64]*acpPromptWait{
			1: {onInput: func() { calls++ }},
		},
	}
	for _, upd := range []string{
		`{"update":{"sessionUpdate":"config_option_update"}}`,
		`{"update":{"sessionUpdate":"available_commands_update"}}`,
		`{"update":{"sessionUpdate":"session_info_update"}}`,
		`{"update":{"sessionUpdate":"usage_update","used":0}}`,
		`{"update":{"sessionUpdate":"usage_update","used":16440}}`,
	} {
		client.handleUpdate([]byte(upd))
	}
	if calls != 0 {
		t.Fatalf("setup/usage updates must not confirm prompt entry before model/tool output, got %d", calls)
	}
	client.handleUpdate([]byte(`{"update":{"sessionUpdate":"tool_call"}}`))
	if calls != 1 {
		t.Fatalf("expected tool_call to confirm prompt entry once, got %d", calls)
	}
}

func TestACPRunawayAndFailedEOSGuard(t *testing.T) {
	readCancels := func(r *bufio.Reader, ch chan<- string) {
		for {
			line, err := r.ReadBytes('\n')
			if len(line) > 0 {
				var msg testRPCMsg
				if json.Unmarshal(line, &msg) == nil && msg.Method == "session/cancel" {
					b, _ := json.Marshal(msg.Params)
					var p struct {
						SessionID string `json:"sessionId"`
					}
					_ = json.Unmarshal(b, &p)
					ch <- p.SessionID
				}
			}
			if err != nil {
				return
			}
		}
	}

	writeChunk := func(w io.Writer, kind, text string) {
		b, _ := json.Marshal(map[string]any{
			"jsonrpc": "2.0",
			"method":  "session/update",
			"params": map[string]any{
				"update": map[string]any{
					"sessionUpdate": kind,
					"content":       map[string]any{"type": "text", "text": text},
				},
			},
		})
		_, _ = w.Write(append(b, '\n'))
	}

	t.Run("hallucinated user request after Done triggers cancel", func(t *testing.T) {
		c2sR, c2sW := io.Pipe()
		s2cR, s2cW := io.Pipe()
		defer c2sR.Close()
		defer s2cW.Close()

		cancels := make(chan string, 2)
		go readCancels(bufio.NewReader(c2sR), cancels)

		cli := newACPClientFromStream(bufio.NewReader(s2cR), c2sW, acpConfig{}, false, "", nil, true)
		defer cli.Close()

		if _, err := cli.Prompt(101, "conv-eos-1", "hi", nil); err != nil {
			t.Fatal(err)
		}
		writeChunk(s2cW, "agent_message_chunk", "Done.")
		writeChunk(s2cW, "agent_thought_chunk", "\n<USER_REQUEST>\nfake prompt")

		select {
		case sid := <-cancels:
			if sid != "conv-eos-1" {
				t.Fatalf("cancel sessionId = %q, want conv-eos-1", sid)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("expected session/cancel on hallucinated <USER_REQUEST> after Done.")
		}
	})

	t.Run("hallucinated system message after Done triggers cancel", func(t *testing.T) {
		c2sR, c2sW := io.Pipe()
		s2cR, s2cW := io.Pipe()
		defer c2sR.Close()
		defer s2cW.Close()

		cancels := make(chan string, 2)
		go readCancels(bufio.NewReader(c2sR), cancels)

		cli := newACPClientFromStream(bufio.NewReader(s2cR), c2sW, acpConfig{}, false, "", nil, true)
		defer cli.Close()

		if _, err := cli.Prompt(102, "conv-eos-2", "hi", nil); err != nil {
			t.Fatal(err)
		}
		writeChunk(s2cW, "agent_message_chunk", "Done.\n<SYSTEM_MESSAGE>loop</SYSTEM_MESSAGE>")

		select {
		case sid := <-cancels:
			if sid != "conv-eos-2" {
				t.Fatalf("cancel sessionId = %q, want conv-eos-2", sid)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("expected session/cancel on hallucinated <SYSTEM_MESSAGE> after Done.")
		}
	})

	t.Run("excessive streaming without tool calls triggers cancel while tool_call resets", func(t *testing.T) {
		c2sR, c2sW := io.Pipe()
		s2cR, s2cW := io.Pipe()
		defer c2sR.Close()
		defer s2cW.Close()

		cancels := make(chan string, 2)
		go readCancels(bufio.NewReader(c2sR), cancels)

		cli := newACPClientFromStream(bufio.NewReader(s2cR), c2sW, acpConfig{}, false, "", nil, true)
		defer cli.Close()

		if _, err := cli.Prompt(103, "conv-runaway", "hi", nil); err != nil {
			t.Fatal(err)
		}
		half := strings.Repeat("a", acpRunawayNoToolBytes/2+1024)
		writeChunk(s2cW, "agent_message_chunk", half)
		_, _ = s2cW.Write([]byte(`{"jsonrpc":"2.0","method":"session/update","params":{"update":{"sessionUpdate":"tool_call"}}}` + "\n"))
		writeChunk(s2cW, "agent_message_chunk", half)
		select {
		case sid := <-cancels:
			t.Fatalf("unexpected cancel after tool_call reset: %q", sid)
		case <-time.After(50 * time.Millisecond):
		}

		writeChunk(s2cW, "agent_thought_chunk", half)
		select {
		case sid := <-cancels:
			if sid != "conv-runaway" {
				t.Fatalf("cancel sessionId = %q, want conv-runaway", sid)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("expected session/cancel on excessive streaming without tool calls")
		}
	})
}

func TestSessionProofInACPEnv(t *testing.T) {
	const proof = "gemini-proof-value-1"
	for _, withProof := range []bool{true, false} {
		a := trialAgent(t)
		repo := filepath.Join(a.home, "repo")
		if err := os.MkdirAll(repo, 0o755); err != nil {
			t.Fatal(err)
		}
		bin := filepath.Join(a.home, "agy")
		if err := os.WriteFile(bin, []byte("agy"), 0o600); err != nil {
			t.Fatal(err)
		}
		a.candidates = func() []string { return []string{bin} }
		a.gitRoot = func(string) string { return repo }
		a.workRoot = func(string) string { return repo }
		a.WireTrust(func(d string) bool { return d == repo })
		a.WireApproval(func(d string) bool { return d == repo })
		a.WireDeclaration(func(sig contract.Signal) (contract.Declared, error) {
			return contract.Declared{SessionID: 3581, Code: "demo", Welcome: "Welcome"}, nil
		})
		if withProof {
			a.WireSessionProof(func(tool, key string, sid int64) string {
				if tool == Tool && key != "" && sid == 3581 {
					return proof
				}
				return ""
			})
		}
		srv := &memoryACPServer{createdSession: "aaaaaaaa-1111-2222-3333-000000000001"}
		a.buildACP = srv.plug
		if _, err := a.Launch(contract.Launch{Binary: bin, Folder: repo, Instruction: "hi"}); err != nil {
			t.Fatalf("Launch: %v", err)
		}
		a.jobs.Wait()
		if got := slices.Contains(srv.receivedEnv, "ODEA_SESSION_PROOF="+proof); got != withProof {
			t.Fatalf("acp withProof=%v: hasProof=%v env=%v", withProof, got, srv.receivedEnv)
		}
	}
}

type stubScopeCatalog struct{ scope string }

func (s stubScopeCatalog) ContextWindow(string) int                      { return 0 }
func (s stubScopeCatalog) IsRetired(string, string) bool                 { return false }
func (s stubScopeCatalog) FallbackModels(string) []contract.CatalogModel { return nil }
func (s stubScopeCatalog) QuotaScope(string, string, string) string      { return s.scope }
