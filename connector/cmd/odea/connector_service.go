package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"odea/connector/internal/api"
	"odea/connector/internal/cmdusage"
	"odea/connector/internal/config"
	"odea/connector/internal/connector"
	"odea/connector/internal/contract"
	"odea/connector/internal/delivery"
	"odea/connector/internal/grammar"
	"odea/connector/internal/incidents"
	"odea/connector/internal/local"
	"odea/connector/internal/operations"
	"odea/connector/internal/state"
	"odea/connector/internal/update"
	"odea/connector/internal/version"
	"odea/shared/apiv3"
)

func startConnectorService(c *connector.Connector, conf *config.MachineConfig, locks []contract.Lock, ch state.Paths, errConf error, log func(string)) int {
	g, err := grammar.Embedded()
	if err != nil {
		log(fmt.Sprintf("grammar: %v", err))
		return grammar.USAGE
	}
	commands := newUsageCollector(c)
	usageFile := filepath.Join(ch.State, "command_usage.json")
	commands.Load(usageFile)
	go commands.Loop()
	service := newOperationsService(c, g, ch, commands, log)
	// Resumed sessions start at Odea's cursors. "livraison": false means no push: the sessions read their own threads.
	deliverer, welcome, watches := serviceDelivery(c, conf, ch, log)
	service.Wakeup = welcome.WakeupOf
	if deliverer != nil {
		c.AfterTerminate = func(tool, key, why string) { deliverer.DropByKey(tool, key, why) }
	}
	wireToolsToConnector(c, welcome)
	registerCoreSignals(service, c, deliverer, welcome, log)
	registerDrainSignals(service, c, deliverer, log)
	registerToolSignals(service, c, log)
	longOnes := map[string]local.RawLongCommand{}
	if deliverer != nil {
		longOnes[contract.SignalWait] = watches.Wait(deliverer, g.Protocol)
	}
	srv := serveLocal(service, c, g, longOnes, ch, errConf, log)
	shutdown := make(chan os.Signal, 1)
	signal.Notify(shutdown, syscall.SIGTERM, os.Interrupt)
	c.Stop = func() { shutdown <- syscall.SIGTERM }
	shut := func() {
		if deliverer != nil {
			deliverer.Shutdown()
		}
		srv.Stop()
		if err := commands.Save(usageFile); err != nil {
			log(fmt.Sprintf("command usage not kept: %v", err))
		}
		for _, v := range locks {
			_ = v.Release()
		}
	}
	closeService = shut
	go func() {
		<-shutdown
		shut()
		os.Exit(0)
	}()
	resumeDelivery(c, deliverer, log)
	startServiceLoops(c, ch, shut, log, deliverer, welcome)
	c.Loop()
	return grammar.OK
}

func decodeCommandUsageAccepted(raw []byte) (apiv3.CommandUsageAcceptedResponse, bool) {
	if len(raw) == 0 {
		return apiv3.CommandUsageAcceptedResponse{}, false
	}
	var resp apiv3.CommandUsageAcceptedResponse
	if json.Unmarshal(raw, &resp) != nil {
		return apiv3.CommandUsageAcceptedResponse{}, false
	}
	return resp, true
}

type usageTotalEntry struct {
	SessionID int64  `json:"session_id"`
	Command   string `json:"command"`
	Outcome   string `json:"outcome"`
	Error     string `json:"error"`
	LeMS      int    `json:"le_ms"`
	Uses      int64  `json:"uses"`
}

type usageTotalsBody struct {
	Totals []usageTotalEntry `json:"totals"`
}

func newUsageCollector(c *connector.Connector) *cmdusage.Collector {
	return &cmdusage.Collector{Send: func(totals []cmdusage.Total) error {
		list := make([]usageTotalEntry, len(totals))
		for i, t := range totals {
			list[i] = usageTotalEntry{
				SessionID: t.Session,
				Command:   t.Command,
				Outcome:   t.Outcome,
				Error:     t.Error,
				LeMS:      t.LeMS,
				Uses:      t.Uses,
			}
		}
		raw, err := c.CallRaw("POST", "/api/v3/connector/usage", usageTotalsBody{Totals: list}, 10*time.Second, 0)
		if err != nil {
			return err
		}
		_, _ = decodeCommandUsageAccepted(raw)
		return nil
	}}
}

func newOperationsService(c *connector.Connector, g *grammar.Grammar, ch state.Paths, commands *cmdusage.Collector, log func(string)) *operations.Service {
	return &operations.Service{
		Usage: commands,
		API: func(alias, method, path string, body any, session int64) (json.RawMessage, error) {
			rep, err := c.Answer(alias, method, path, body, operations.CallS, session)
			if err == nil && method == "POST" && strings.HasSuffix(path, "/messages") {
				c.WakeSessions(false)
			}
			return rep, err
		},
		FrenchUse:         frenchUseFile(),
		BlockVersionsFile: filepath.Join(ch.State, "doc_versions.json"),
		Catalog:           c.Catalog,
		Protection:        c.SessionProtection,
		Location:          c.Location,
		Machine:           c.Machine, Tools: c.Tools, Grammar: g, Journal: log, ToolState: c.ToolState,
		BinaryVersion: version.Version,
		Download: func(ch string, session int64) (*api.File, error) {
			return c.Download(ch, 300*time.Second, session, apiv3.AttachmentMaxBytes)
		},
		DownloadWithAlias: func(alias, ch string, session int64) (*api.File, error) {
			return c.DownloadWithAlias(alias, ch, 300*time.Second, session, apiv3.AttachmentMaxBytes)
		},
		Deposit: func(ch string, bytesList []byte, session int64) (json.RawMessage, error) {
			return c.Deposit(ch, bytesList, operations.RepositoryType, 300*time.Second, session)
		},
		DepositWithAlias: func(alias, ch string, bytesList []byte, session int64) (json.RawMessage, error) {
			return c.DepositWithAlias(alias, ch, bytesList, operations.RepositoryType, 300*time.Second, session)
		},
	}
}

func wireToolsToConnector(c *connector.Connector, welcome *delivery.Welcome) {
	// cursor-agent --trust comes only from the roots confirmed in Odea.
	// The repository must be approved in Odea (ticked, or under a trusted root): otherwise no spawn, no trust.
	for _, o := range c.Tools {
		if j, ok := o.(contract.TrustByConnector); ok {
			j.WireTrust(c.TrustForLaunch)
		}
		if j, ok := o.(contract.RepositoryApproval); ok {
			j.WireApproval(c.ApprovedForLaunch)
		}
		if tz, ok := o.(interface{ WireTimeZone(func() *time.Location) }); ok {
			tz.WireTimeZone(c.Location)
		}
	}
	// The sessions no hook declares (cursor-agent -p) are declared by the
	// connector itself, which spawned them.
	for _, o := range c.Tools {
		if d, ok := o.(contract.DeclaredByConnector); ok {
			d.WireDeclaration(welcome.DeclareLaunched)
		}
		if f, ok := o.(contract.WelcomeSheetByConnector); ok {
			f.WireWelcomeSheet(welcome.ReadWelcomeSheet)
		}
		if p, ok := o.(contract.SessionProofByConnector); ok {
			p.WireSessionProof(c.SessionProof)
		}
	}
}

func registerCoreSignals(service *operations.Service, c *connector.Connector, deliverer *delivery.Deliverer, welcome *delivery.Welcome, log func(string)) {
	unsub := &delivery.Unsubscription{Call: welcome.Call, Deliverer: deliverer, Welcome: welcome, Journal: log,
		Sessions:   func() ([]local.SessionEntry, error) { return service.Sessions(operations.SessionsRereadS) },
		Identifier: service.Identifier}
	service.Signals = map[string]operations.Signal{
		contract.SignalStart:      signalOf(welcome.Start),
		contract.SignalEndCheck:   signalOf(welcome.EndCheck),
		contract.SignalOff:        unsub.Off,
		contract.SignalRateLimits: recordRateLimitsHandler(c),
		"incident":                incidentSignalHandler(),
		operations.UsageSignal:    service.CountUnreadable,
	}
	hostname, _ := os.Hostname()
	incidents.SetDefault(incidents.New(c.URL, c.Token, hostname))
}

func registerDrainSignals(service *operations.Service, c *connector.Connector, deliverer *delivery.Deliverer, log func(string)) {
	// The drain does not wait for its own caller: when the signal carries an update, the calling session's turn is removed from the list.
	drain := &drainSet{}
	service.Signals[turnsInFlightSignal] = func(sig json.RawMessage, pid int, aPID bool) ([]byte, error) {
		version, hints := drainSignal(sig)
		turns := turnsInFlight(c.Tools)
		excluded := false
		if version != "" {
			turns, excluded = update.WithoutTurnOf(turns, callingSession(service, pid, aPID, hints))
		}
		turns = append(turns, c.ActionsInFlight()...)
		drain.noteDown(version, turns, excluded, log)
		l := fmt.Sprintf("%d turn(s) in flight", len(turns))
		if excluded {
			l += " (that of the command excluded)"
		}
		if turns == nil {
			turns = []string{}
		}
		return encodeSignalJSON(turnsInFlightReply{Code: grammar.OK, Output: l, Turns: turns})
	}
	// The suspension carries a deadline, so a service never stays mute by accident; the explicit lift remains.
	service.Signals[suspendDeliverySignal] = func(sig json.RawMessage, _ int, _ bool) ([]byte, error) {
		c.CloseIntake()
		if deliverer == nil {
			return encodeSignalJSON(signalMessageReply{Code: grammar.OK, Output: "no delivery on this service"})
		}
		reason := "update asked at the socket"
		if r := decodeSignalFields(sig).Reason; r != "" {
			reason = r
		}
		deliverer.Suspend(reason)
		return encodeSignalJSON(signalMessageReply{Code: grammar.OK, Output: "delivery suspended"})
	}
	service.Signals[liftDeliverySignal] = func(json.RawMessage, int, bool) ([]byte, error) {
		c.OpenIntake()
		if deliverer != nil {
			deliverer.Lift()
		}
		return encodeSignalJSON(signalMessageReply{Code: grammar.OK, Output: "delivery resumed"})
	}
}

func registerToolSignals(service *operations.Service, c *connector.Connector, log func(string)) {
	service.Signals[connector.ToolSignal] = func(json.RawMessage, int, bool) ([]byte, error) {
		view := c.ToolsView()
		stale := c.StaleView()
		if stale == nil {
			stale = []connector.StaleServiceEntry{}
		}
		return encodeSignalJSON(toolsSignalReply{
			Code:   grammar.OK,
			Output: fmt.Sprintf("%d tool(s)", len(view)),
			Tools:  view,
			Stale:  stale,
		})
	}
	for _, o := range c.Tools {
		if s, ok := o.(contract.ExtraSignals); ok {
			for name, f := range s.Signals(c, c.Tools) {
				service.Signals[name] = adaptSignalFunc(f)
			}
		}
	}
	// On Windows, stop at the request of a newer version (its takeover, or
	// `odea update`), never of an equal or older version. Elsewhere,
	// the service manager stops the instance in place itself: no signal.
	if runtime.GOOS == "windows" {
		service.Signals[stopSignal] = shutdownSignal(c, log)
	}
}

func serveLocal(service *operations.Service, c *connector.Connector, g *grammar.Grammar, longOnes map[string]local.RawLongCommand, ch state.Paths, errConf error, log func(string)) *local.Server {
	permissions := &connector.Permissions{
		Call: func(m, ch string, body any, d time.Duration) (json.RawMessage, error) {
			return c.CallRaw(m, ch, body, d, 0)
		},
		Identifier: func(pid int, aPID bool) (int64, string, error) {
			id, err := service.Identifier(pid, aPID, nil, "")
			if err != nil {
				return 0, "", err
			}
			return id.SessionID, id.AgentType, nil
		},
		Journal: log, Protocol: g.Protocol}
	longOnes[connector.PermissionSignal] = permissions.Long()
	srv := &local.Server{Address: serviceAddress(), Machine: c.Machine, RawHandle: service.Handle, Journal: log,
		MaxRequest: g.Limits.MaxRequest, Protocol: g.Protocol, RawLongSlots: longOnes}
	if err := srv.Start(); err != nil {
		log(fmt.Sprintf("local socket not started: %v", err))
	} else {
		go markReady(c, ch, errConf == nil, log)
	}
	return srv
}

func resumeDelivery(c *connector.Connector, deliverer *delivery.Deliverer, log func(string)) {
	// Readopt the surviving cursor-agent turns before the deliverer judges
	// their pulse (a first turn without session_id would be detached).
	for _, o := range c.Tools {
		if r, ok := o.(contract.ResumesTurns); ok {
			r.ResumeTurns()
		}
	}
	if deliverer != nil {
		resumedList := deliverer.Resume()
		l := ""
		if len(resumedList) > 0 {
			var s []string
			for _, r := range resumedList {
				s = append(s, fmt.Sprint(r))
			}
			l = " (" + strings.Join(s, ", ") + ")"
		}
		log(fmt.Sprintf("delivery: %d session(s) resumed%s", len(resumedList), l))
		deliverer.Start()
	}
}

func startServiceLoops(c *connector.Connector, ch state.Paths, shut func(), log func(string), deliverer *delivery.Deliverer, welcome *delivery.Welcome) {
	for _, line := range c.PermissionNotices() {
		log(line)
	}
	go welcome.Loop()
	go c.AccountsLoop()
	go c.RotationLoop()
	go c.ConnectionsLoop()
	go c.ReconnectionLoop()
	go c.LoadLoop()
	if c.Metrics != nil {
		go c.SessionsLoop()
	}
	if !config.Read().NoUpdate {
		go c.RestartLoop()
		go updateLoop(c, ch, shut, log, deliverer)
	}
}

type turnsInFlightReply struct {
	Code   int      `json:"code"`
	Output string   `json:"output"`
	Turns  []string `json:"turns"`
}

type signalMessageReply struct {
	Code   int    `json:"code"`
	Output string `json:"output"`
}

type codeOnlySignalReply struct {
	Code int `json:"code"`
}

type toolsSignalReply struct {
	Code   int                           `json:"code"`
	Output string                        `json:"output"`
	Tools  []connector.ToolView          `json:"tools"`
	Stale  []connector.StaleServiceEntry `json:"stale"`
}

type adaptedSignalReply struct {
	Code     int             `json:"code"`
	Output   string          `json:"output"`
	Allowed  json.RawMessage `json:"allowed,omitempty"`
	Reason   string          `json:"reason,omitempty"`
	Subagent *bool           `json:"subagent,omitempty"`
	Messages *string         `json:"messages,omitempty"`
	Hand     *string         `json:"hand,omitempty"`
}

func encodeSignalJSON(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, err
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}

type socketSignalFields struct {
	Reason     string `json:"reason"`
	Key        string `json:"key"`
	Name       string `json:"name"`
	Source     string `json:"source"`
	Repository string `json:"repository"`
	Cwd        string `json:"cwd"`
}

func decodeSignalFields(raw json.RawMessage) socketSignalFields {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) || b[0] != '{' {
		return socketSignalFields{}
	}
	var out socketSignalFields
	_ = json.Unmarshal(b, &out)
	return out
}

func adaptSignalFunc(f contract.SignalFunc) operations.Signal {
	return func(raw json.RawMessage, pid int, hasPID bool) ([]byte, error) {
		fields := decodeSignalFields(raw)
		sig := contract.Signal{
			Key:        fields.Key,
			Name:       fields.Name,
			Source:     fields.Source,
			Repository: fields.Repository,
			Cwd:        fields.Cwd,
		}
		reply, err := f(contract.SignalRequest{Signal: sig, PeerPID: pid, HasPID: hasPID})
		if err != nil {
			return nil, err
		}
		out := adaptedSignalReply{
			Code:     reply.Code,
			Output:   reply.Output,
			Reason:   reply.Reason,
			Subagent: reply.Subagent,
		}
		if reply.IncludeAllowed {
			if reply.Allowed != nil {
				if *reply.Allowed {
					out.Allowed = json.RawMessage("true")
				} else {
					out.Allowed = json.RawMessage("false")
				}
			} else {
				out.Allowed = json.RawMessage("null")
			}
		}
		if reply.WithMessages {
			m := reply.Messages
			out.Messages = &m
		}
		if reply.WithHand {
			h := reply.Hand
			out.Hand = &h
		}
		return encodeSignalJSON(out)
	}
}

func signalOf(f func(any, int, bool) json.RawMessage) operations.Signal {
	return func(sig json.RawMessage, pid int, aPID bool) ([]byte, error) { return []byte(f(sig, pid, aPID)), nil }
}

func recordRateLimitsHandler(c *connector.Connector) operations.Signal {
	return func(sig json.RawMessage, _ int, _ bool) ([]byte, error) {
		now := time.Now()
		for _, o := range c.Tools {
			if r, ok := o.(contract.RateLimitsRecorder); ok {
				r.RecordRateLimits(sig, now)
			}
		}
		return encodeSignalJSON(codeOnlySignalReply{Code: grammar.OK})
	}
}

func incidentSignalHandler() operations.Signal {
	return func(sig json.RawMessage, _ int, _ bool) ([]byte, error) {
		b := bytes.TrimSpace(sig)
		if len(b) > 0 && b[0] == '{' {
			var inc incidents.Incident
			if json.Unmarshal(b, &inc) == nil && (inc.Kind != "" || inc.Message != "" || inc.SessionCode != "" || inc.Agent != "" || inc.Tool != "" || inc.Severity != "" || inc.Details != nil) {
				incidents.Report(inc)
			}
		}
		return encodeSignalJSON(signalMessageReply{Code: grammar.OK, Output: "ok"})
	}
}

func quietOutage() float64 {
	raw := config.Read().QuietOutageS
	if raw == "" {
		return delivery.QuietOutageS
	}
	f, err := strconv.ParseFloat(raw, 64)
	if err != nil {
		return delivery.QuietOutageS
	}
	return math.Max(0, f)
}

// Messaging tokens are kept on disk (livraisons.json, 0600) and purged when the session dies.
func serviceDelivery(c *connector.Connector, conf *config.MachineConfig, ch state.Paths, log func(string)) (*delivery.Deliverer, *delivery.Welcome, *delivery.Watches) {
	call := func(m, ch string, body any, d time.Duration, s int64) (json.RawMessage, error) {
		return c.AgentAnswer(delivery.Agent, m, ch, body, d, s)
	}
	watches := &delivery.Watches{}
	var l *delivery.Deliverer
	if conf.Delivery != nil && !*conf.Delivery {
		log("delivery disabled (\"livraison\": false): no push, sessions read their threads")
	} else {
		l = delivery.NewDeliverer(call, c.Tools, c.Machine)
		l.ToolState, l.Journal, l.QuietOutageS, l.WatchUp = c.ToolState, log, quietOutage(), watches.Up
		l.OnActivity, l.OnEnded = c.WakeSessions, c.MarkSessionEnded
		l.Use, c.OnToolReleased = c.UseTool, l.Wakeup.Set
		if ch.Deliveries != "" {
			l.File, l.KeepTokens = ch.Deliveries, true
		}
	}
	a := delivery.NewWelcome(call, c.Machine, l)
	a.Tools = c.Tools
	a.Project = c.DeclaredProjectRoot
	a.ToolState, a.Journal, a.URL = c.ToolState, log, c.URL
	a.Secrets = c.Secrets
	if ch.Update != "" {
		updatePath := ch.Update
		a.UpdateOnTrial = func() bool {
			return update.Read(updatePath).OnTrial(version.Version)
		}
	}
	a.OnDeclaration = func() { c.WakeSessions(true) }
	// The mode of the spawn, for the "Permissions" line of a session born
	// from an action whose hook shim did not see the mode.
	a.LaunchPermission = c.LaunchPermission
	a.PushServed = true
	if exe, err := os.Executable(); err == nil {
		a.Binary = exe
	} else {
		a.Binary = "odea"
	}
	return l, a, watches
}
