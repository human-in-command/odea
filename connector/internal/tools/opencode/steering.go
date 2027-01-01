package opencode

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"odea/connector/internal/tools/turnspine"
)

const (
	steerConfirmWait = 30 * time.Minute
	steerPollStep    = 2 * time.Second
	endedMax         = 512
	pollLimit        = 10
)

var steerSpec = turnspine.SteerSpec{
	Header:      turnspine.BatchHeader,
	Text:        turnspine.SteerText,
	MarkerID:    turnspine.MarkerIDRe,
	ConfirmWait: steerConfirmWait,
}

// Turns go behind a server on the measured CLI (1.x); elsewhere a turn is
// `opencode run` alone.
func (a *Agent) serverTurns(modern bool) bool { return a.serve && !modern && a.Goos != "windows" }

func (a *Agent) withServer(argv []string, modern bool) []string {
	if !a.serverTurns(modern) || len(argv) == 0 {
		return argv
	}
	self, err := os.Executable()
	if err != nil || self == "" {
		return argv
	}
	return relayWrap(self, argv)
}

// The helper's password is written 0600 for a restarted connector and given to it
// through its environment.
func (a *Agent) launchTurnFile(argv []string, folder string, env []string, input, output, errs string) (turnspine.Turn, error) {
	if !isServerLaunch(argv) {
		return turnspine.StartOnFiles(argv, folder, env, input, output, errs)
	}
	serverPath, passwordPath := turnFiles(errs)
	clearTurnTraces(serverPath)
	raw := make([]byte, 24)
	if _, err := rand.Read(raw); err != nil {
		return nil, err
	}
	pw := hex.EncodeToString(raw)
	if err := os.WriteFile(passwordPath, []byte(pw), 0o600); err != nil {
		return nil, err
	}
	env = append(append([]string(nil), env...), passwordEnv+"="+pw)
	t, err := turnspine.StartOnFiles(fillServerPaths(argv, errs, output), folder, env, input, output, errs)
	if err != nil {
		_ = os.Remove(passwordPath)
	}
	return t, err
}

func (a *Agent) bookFor(key string, steered turnspine.Hands, convKey string) *turnspine.HandBook {
	a.smu.Lock()
	defer a.smu.Unlock()
	if a.books == nil {
		a.books = map[string]*turnspine.HandBook{}
	}
	if a.ended[key] {
		return nil
	}
	b := a.books[key]
	if b == nil {
		b = turnspine.NewHandBook()
		b.Restore(convKey, steered)
		a.books[key] = b
	}
	return b
}

func (a *Agent) dropBook(key string) {
	a.smu.Lock()
	delete(a.books, key)
	delete(a.polling, key)
	if a.ended == nil || len(a.ended) >= endedMax {
		a.ended = map[string]bool{} // bounded: a turn this old takes no late hand anyway
	}
	a.ended[key] = true
	a.smu.Unlock()
}

type serverPort struct {
	hc      *http.Client
	url     string
	pw      string
	sid     string
	model   string
	variant string
	errs    string
	out     string
	reads   *stepRead
}

// The id has the server's form (msg_ + 12 hex digits of time + 14 characters): it
// sorts by time, as OpenCode's loop needs; a retry of a hand gives the same id.
func messageIDFor(hand string) string {
	nanos, _, _ := strings.Cut(hand, "-")
	n, err := strconv.ParseInt(nanos, 10, 64)
	if err != nil || n <= 0 {
		n = time.Now().UnixNano()
	}
	sum := sha256.Sum256([]byte(hand))
	return fmt.Sprintf("msg_%012x%s", (n/1e6*0x1000)&0xffffffffffff, hex.EncodeToString(sum[:])[:14])
}

func (p *serverPort) messageID(hand string) string { return messageIDFor(hand) }

type promptPart struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

type promptModel struct {
	ProviderID string `json:"providerID"`
	ModelID    string `json:"modelID"`
}

type promptPayload struct {
	MessageID string       `json:"messageID"`
	Parts     []promptPart `json:"parts"`
	Model     *promptModel `json:"model,omitempty"`
	Variant   string       `json:"variant,omitempty"`
}

// Model and reasoning level go with each message: without them the server picks
// its own default.
func promptBody(messageID, text, model, variant string) []byte {
	body := promptPayload{
		MessageID: messageID,
		Parts:     []promptPart{{Type: "text", Text: text}},
		Variant:   variant,
	}
	if prov, id, ok := strings.Cut(model, "/"); ok && prov != "" && id != "" {
		body.Model = &promptModel{ProviderID: prov, ModelID: id}
	}
	b, _ := json.Marshal(body)
	return b
}

// POST returns 204; the turn sees the message after the tool in flight. The id
// derives from the hand: a retry is never a new message.
func (p *serverPort) Send(hand, text string) bool {
	end, ok := beginSend(p.errs, p.messageID(hand))
	if !ok {
		return false
	}
	defer end()
	b := promptBody(p.messageID(hand), text, p.model, p.variant)
	req, err := http.NewRequest(http.MethodPost, p.url+"/session/"+p.sid+"/prompt_async", bytes.NewReader(b))
	if err != nil {
		return false
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(serverUser, p.pw)
	resp, err := p.hc.Do(req)
	if err != nil {
		// The answer is unknown (a timeout): the server may have the message, so it is
		// asked by its id. Only a definite "no" gives the hand back: giving it back on an
		// unanswered check would send the same messages again under another hand.
		have, known := p.recorded(p.messageID(hand))
		return have || !known
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK
}

// Known only for a definite answer: 200 (it has it) or 404 (it has not). A 5xx, a
// 401 or a transport error tells nothing.
func (p *serverPort) recorded(id string) (have, known bool) {
	req, err := http.NewRequest(http.MethodGet, p.url+"/session/"+p.sid+"/message/"+id, nil)
	if err != nil {
		return false, false
	}
	req.SetBasicAuth(serverUser, p.pw)
	resp, err := p.hc.Do(req)
	if err != nil {
		return false, false
	}
	_ = resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusOK:
		return true, true
	case http.StatusNotFound:
		return false, true
	}
	return false, false
}

func turnIsClosed(errs string) bool {
	if errs == "" {
		return false
	}
	serverPath, _ := turnFiles(errs)
	_, err := os.Stat(turnClosedPath(serverPath))
	return err == nil
}

func (p *serverPort) answered() []sessionMessage {
	if p.url != "" {
		fetch := func() ([]sessionMessage, error) { return fetchMessages(p.hc, p.url, p.pw, p.sid, pollLimit) }
		if p.reads == nil {
			if msgs, err := fetch(); err == nil {
				return answeredUsers(msgs)
			}
		} else if msgs, ok := p.reads.read(p.out, fetch); ok {
			return answeredUsers(msgs)
		}
	}
	return answeredInOutput(p.out)
}

func (p *serverPort) Markers() []turnspine.HandSeen { return markersOf(p.answered()) }

func markersOf(msgs []sessionMessage) []turnspine.HandSeen {
	var out []turnspine.HandSeen
	for _, m := range msgs {
		out = append(out, turnspine.MarkersIn(m.Text)...)
	}
	return out
}

func answeredInOutput(path string) []sessionMessage {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return answeredFromOutput(string(b))
}

func answeredFromOutput(output string) []sessionMessage {
	var out []sessionMessage
	for _, l := range strings.Split(output, "\n") {
		if !strings.Contains(l, `"odea_entered"`) {
			continue
		}
		var e event
		if json.Unmarshal([]byte(l), &e) == nil && e.Type == "odea_entered" && e.Part.Text != "" {
			out = append(out, sessionMessage{Role: "user", Text: e.Part.Text})
		}
	}
	return out
}

func (a *Agent) livePort(key string) (*serverPort, *persistedTurn, *conversation) {
	a.Mu.Lock()
	c := a.Convs[key]
	if c == nil || c.SpineTerminated() {
		a.Mu.Unlock()
		return nil, nil, nil
	}
	ev := c.SpinePersisted()
	sid, model, variant := c.Conversation, c.Model, c.Variant
	a.Mu.Unlock()
	if ev == nil || ev.Errors == "" || !a.alive(ev.PID, ev.Start) || turnIsClosed(ev.Errors) {
		return nil, nil, nil
	}
	url, pw, ok := readServer(ev.Errors)
	if !ok {
		return nil, nil, nil
	}
	if sid == "" {
		b, _ := os.ReadFile(ev.Output)
		sid = ParseOutput(string(b)).Session
	}
	if sid == "" {
		return nil, nil, nil
	}
	return &serverPort{hc: &http.Client{Timeout: 5 * time.Second}, url: url, pw: pw, sid: sid, model: model, variant: variant, errs: ev.Errors, out: ev.Output, reads: a.readsFor(key, ev.Errors)}, ev, c
}

// Waiting messages are handed to the turn's server; they count as received once a
// step started after them.
func (a *Agent) SteerWaiting(key string) bool {
	p, ev, _ := a.livePort(key)
	if p == nil {
		a.watchAttach(key)
		return false
	}
	tk := turnspine.TurnKey(ev)
	a.Mu.Lock()
	steered := turnspine.HandsOf(ev)
	a.Mu.Unlock()
	book := a.bookFor(tk, steered, key)
	if book == nil {
		return false
	}
	if !turnspine.SteerWaiting(&a.Core, key, p, book, steerSpec) {
		return false
	}
	a.startPolling(tk, key, book)
	return true
}

func (a *Agent) turnInFlight(key string) bool {
	a.Mu.Lock()
	c := a.Convs[key]
	if c == nil || c.SpineTerminated() {
		a.Mu.Unlock()
		return false
	}
	ev := c.SpinePersisted()
	a.Mu.Unlock()
	return ev != nil && ev.Errors != "" && a.alive(ev.PID, ev.Start) && !turnIsClosed(ev.Errors)
}

// A message waits while a turn's session is not attached yet (the server's cold
// start): nothing else would hand it over before the turn ends.
func (a *Agent) watchAttach(key string) {
	if !a.turnInFlight(key) {
		return // no turn: the queue starts one that carries the messages itself
	}
	a.smu.Lock()
	if a.attaching == nil {
		a.attaching = map[string]bool{}
	}
	if a.attaching[key] {
		a.smu.Unlock()
		return
	}
	a.attaching[key] = true
	a.smu.Unlock()
	a.SpineInBackground(func() {
		defer func() {
			a.smu.Lock()
			delete(a.attaching, key)
			a.smu.Unlock()
		}()
		for a.turnInFlight(key) {
			if p, _, _ := a.livePort(key); p != nil && launchPromptLanded(p) && a.SteerWaiting(key) {
				return
			}
			a.waitSteer()
		}
	})
}

// A session id exists before the run posts its launch prompt: a message handed in
// between would race it on the same session. A failed read is "not yet".
func launchPromptLanded(p *serverPort) bool {
	msgs, err := fetchMessages(p.hc, p.url, p.pw, p.sid, pollLimit)
	return err == nil && hasUserMessage(msgs)
}

func hasUserMessage(msgs []sessionMessage) bool {
	for _, m := range msgs {
		if m.Role == "user" {
			return true
		}
	}
	return false
}

func (a *Agent) startPolling(tk, key string, book *turnspine.HandBook) {
	a.smu.Lock()
	if a.polling == nil {
		a.polling = map[string]bool{}
	}
	if a.polling[tk] {
		a.smu.Unlock()
		return
	}
	a.polling[tk] = true
	a.smu.Unlock()
	// The book is emptied and the flag cleared in one step under smu: a hand added
	// meanwhile is seen, or it starts a poll.
	idle := func() bool {
		a.smu.Lock()
		defer a.smu.Unlock()
		if len(book.IDs()) > 0 {
			return false
		}
		delete(a.polling, tk)
		return true
	}
	a.SpineInBackground(func() {
		for {
			p, _, _ := a.livePort(key)
			if p == nil {
				a.smu.Lock()
				delete(a.polling, tk)
				a.smu.Unlock()
				return
			}
			if idle() {
				return
			}
			hands, _ := book.Credit(p.Markers())
			for hand := range hands {
				turnspine.ConfirmHand(&a.Core, book, hand)
			}
			a.waitSteer()
		}
	})
}

func (a *Agent) waitSteer() {
	if a.Sleep != nil {
		a.Sleep(steerPollStep)
		return
	}
	time.Sleep(steerPollStep)
}

func (a *Agent) finishSteers(key, tk string, steered turnspine.Hands, output string) {
	a.smu.Lock()
	delete(a.reads, key)
	a.smu.Unlock()
	if tk == "" {
		return
	}
	a.smu.Lock()
	book := a.books[tk]
	a.smu.Unlock()
	if book == nil && (len(steered.Steered) > 0 || len(steered.Entered) > 0) {
		book = a.bookFor(tk, steered, key)
	}
	if book != nil {
		turnspine.FinishSteers(&a.Core, book, &outputPort{output: output})
	}
	a.dropBook(tk)
}

type outputPort struct{ output string }

func (p *outputPort) Send(string, string) bool { return false }

// Without the helper's whole record, nothing is given back.
func (p *outputPort) Complete() bool { return strings.Contains(p.output, `"odea_entered_done"`) }
func (p *outputPort) Markers() []turnspine.HandSeen {
	return markersOf(answeredFromOutput(p.output))
}

func clearTurnTraces(serverPath string) {
	_ = os.Remove(serverPath)
	_ = os.Remove(turnClosedPath(serverPath))
	removeSendMarkers(serverPath)
}
