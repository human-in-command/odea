package shared

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

const postgresFolder = "../../adapters/postgres"

var gestureOfWrite = map[string]string{
	"CreateThread":           "StructureGestureOpenThread",
	"CreateLaunchThread":     "StructureGestureOpenThread",
	"AddParticipant":         "StructureGestureEnterThread",
	"AddThreadParticipant":   "StructureGestureEnterThread",
	"AutoJoinSpawnedSession": "StructureGestureEnterThread",
	"RemoveParticipant":      "StructureGestureLeaveThread",
	"CloseThread":            "StructureGestureCloseThread",
	"ReopenThread":           "StructureGestureReopenThread",
	"RenameThreadSubject":    "StructureGestureRenameThread",
	"ApplyThreadGoal":        "StructureGestureRenameThread",
	"CreateWakeup":           "StructureGestureWake",
	"CreateRequestStatus":    "StructureGestureWake",
	"AppendThreadRequest":    "StructureGestureWake",
	"CreateBreadcrumb":       "StructureGestureAlertAbove",
	"InsertSignalBreadcrumb": "StructureGestureAlertAbove",
	"InsertDeckBreadcrumb":   "StructureGestureAlertAbove",
	"MarkDeckReady":          "StructureGestureQuestionOwner",
	"RedeliverDeck":          "StructureGestureQuestionOwner",
	"CreateHandoff":          "StructureGestureChangeLevel",

	"CreateBlock":             "StructureGestureQuestionOwner",
	"UpdateBlockEdit":         "StructureGestureQuestionOwner",
	"InsertAttachmentBlock":   "StructureGestureQuestionOwner",
	"UpdateBlockArchiveState": "StructureGestureQuestionOwner",
}

var gestureOfAction = map[string]string{
	"ActionTypeSessionSpawn":     "StructureGestureLaunchSession",
	"ActionTypeSessionEffortSet": "StructureGestureChangeLevel",
}

type callerGesture struct{ caller, gesture string }

var observedByCaller = map[string]callerGesture{
	"messaging.addCreateThreadParticipants AddParticipant":       {"createThreadInTx", "StructureGestureOpenThread"},
	"messaging.addInviteParticipant AddParticipant":              {"inviteParticipantInTx", "StructureGestureEnterThread"},
	"messaging.addJoinThreadParticipant AddParticipant":          {"makeEntry", "StructureGestureEnterThread"},
	"messaging.addPostAuthorParticipant AddParticipant":          {"postMessageInTx", "StructureGestureEnterThread"},
	"messaging.createPostMessageRecord CreateRequestStatus":      {"postMessageInTx", "StructureGestureWake"},
	"messaging.matchHumanPostParticipant AddParticipant":         {"postMessageInTx", "StructureGestureWake"},
	"messaging.resolveQuestionPostRecipient AddParticipant":      {"postMessageInTx", "StructureGestureWake"},
	"messaging.addInviteeParticipant AddParticipant":             {"inviteParticipantInTx", "StructureGestureEnterThread"},
	"launch.joinSpawnedSessionThreadInTx AutoJoinSpawnedSession": {"createLaunchActionInTx", "StructureGestureLaunchSession"},
	"handoff.launchRequestedHandoffNote ActionTypeSessionSpawn":  {"createRequestedHandoff", "StructureGestureChangeLevel"},
	"handoff.launchHandoffDeposit ActionTypeSessionSpawn":        {"createRequestedHandoff", "StructureGestureChangeLevel"},
	"content.writeBlockArchive UpdateBlockArchiveState":          {"ToggleBlockArchive", "StructureGestureQuestionOwner"},
}

var notJudged = map[string]string{
	"content.WarnAgent InsertDeckBreadcrumb":                        "tells an agent about a remark or an answer on a document",
	"messaging.notifyJoinRequestCreator InsertSignalBreadcrumb":     "asks to enter: the entry itself is judged",
	"messaging.rejectEntryRequest InsertSignalBreadcrumb":           "answers someone who asked to enter",
	"handoff.createInTurnNoticeHandoffTx CreateHandoff":             "automatic handoff",
	"handoff.launchInTurnNoticeImmediateTx ActionTypeSessionSpawn":  "automatic handoff",
	"handoff.launchQueuedDepositedHandoffTx ActionTypeSessionSpawn": "automatic handoff",
	"handoff.launchRescuedSuccessor ActionTypeSessionSpawn":         "Odea rescues a handoff without a note",
	"handoff.launchWokenSuccessor ActionTypeSessionSpawn":           "Odea wakes a sleeping session",
	"handoff.repointHandoffToNextToolTx ActionTypeSessionSpawn":     "Odea retries a refused handoff or wake-up launch on the next eligible tool",
	"launch.spawnReliefRetry CreateHandoff":                         "Odea relieves a session whose subscription fails",
	"messaging.addCreateThreadParticipants CreateBreadcrumb":        "tells the invited about the opening",
	"messaging.addInviteParticipant CreateBreadcrumb":               "tells the invited about the invitation",
	"messaging.createReactionBreadcrumb CreateBreadcrumb":           "tells the author about a reaction",
	"messaging.finalizePendingInviteDecision CreateBreadcrumb":      "tells the invited about the decision",
	"messaging.installTemplate CreateWakeup":                        "written in the template, whose opening is judged",
	"messaging.notifyClosedLeaveRequestsInTx CreateBreadcrumb":      "Odea tells who waited for the one who leaves",
	"messaging.openAnnouncementLiaisonThread AddParticipant":        "thread Odea opens for an announcement",
	"messaging.openAnnouncementLiaisonThread CreateBreadcrumb":      "thread Odea opens for an announcement",
	"messaging.openAnnouncementLiaisonThread CreateThread":          "thread Odea opens for an announcement",
}

var gestureSQL = map[string]*regexp.Regexp{
	"opens a thread":          regexp.MustCompile(`(?is)\bINSERT\s+INTO\s+threads\b`),
	"enters a thread":         regexp.MustCompile(`(?is)\bINSERT\s+INTO\s+thread_participants\b`),
	"leaves a thread":         regexp.MustCompile(`(?is)\bDELETE\s+FROM\s+thread_participants\b`),
	"changes a thread":        regexp.MustCompile(`(?is)\bUPDATE\s+threads\b(?:[^W]|W[^H])*?\b(state|subject|goal)\s*=\s*[$'C]`),
	"plans a wake-up":         regexp.MustCompile(`(?is)\bINSERT\s+INTO\s+wakeups\b`),
	"asks someone":            regexp.MustCompile(`(?is)\bINSERT\s+INTO\s+request_statuses\b`),
	"signals someone":         regexp.MustCompile(`(?is)\bINSERT\s+INTO\s+breadcrumbs\b`),
	"requests a handoff":      regexp.MustCompile(`(?is)\bINSERT\s+INTO\s+handoffs\b`),
	"asks in a document":      regexp.MustCompile(`(?is)\b(INSERT\s+INTO\s+blocks\b[^)]*\bchoices\b|UPDATE\s+blocks\s+SET\b[^;]*\bchoices\s*=)`),
	"restores in a document":  regexp.MustCompile(`(?is)\bUPDATE\s+blocks\s+SET\b[^;]*\barchived_at\s*=`),
	"delivers a document":     regexp.MustCompile(`(?is)\bUPDATE\s+decks\s+SET\s+state\s*=\s*'ready'`),
	"launches or sets levels": regexp.MustCompile(`(?is)\bINSERT\s+INTO\s+actions\b`),
}

var sqlOutsideTheGestures = map[string]string{
	"AcceptPendingInvitations":              "invitations judged again by the session that enters",
	"ApplyAcceptedProposalToBlock":          "the choices of the panel stay the same",
	"ArchivePanelContents":                  "the contents of a panel carry no choice",
	"ArchiveThread":                         "Odea archives",
	"CloseStandingThreads":                  "AskChange allowed the change of structure, or the owner accepted it: the plan drops this thread",
	"CloseThreadNoAgent":                    "Odea closes",
	"ColdCloseThread":                       "Odea closes",
	"CreateAction":                          "judged by type of action",
	"CreateAutoHandoff":                     "automatic handoff",
	"CreateBrowseAction":                    "reads a folder",
	"CreateConsentAction":                   "asks for a consent",
	"CreateDocument":                        "a document starts without a choice",
	"CreatePermissionWait":                  "waits for a permission",
	"CreateToolUpdateAction":                "updates a tool",
	"CreateWorkerAction":                    "Odea acts",
	"ExpireAvailability":                    "Odea ends an availability",
	"InsertBreadcrumb":                      "Odea signals",
	"InsertSessionBreadcrumb":               "Odea tells a session about its handoff",
	"LeaveStandingThread":                   "AskChange allowed the change of structure, or the owner accepted it: the plan takes this seat out of the thread",
	"NotifySecretSender":                    "tells the sender about an approval",
	"NotifyTerminationRequester":            "tells the requester about a decision",
	"RemoveExpiredSessionFromThreads":       "the session has ended",
	"RemoveSessionFromOpenThreads":          "the session has ended",
	"RestorePanelContents":                  "the contents of a panel carry no choice",
	"RevokeAvailabilityTx":                  "the owner ends an availability",
	"RewriteStandingThread":                 "AskChange allowed the change of structure, or the owner accepted it: the plan renames the thread or changes its goal",
	"applyBlockReencryptRow":                "changes the key, not the choices",
	"bumpDocumentBlockVersion":              "the choices of the document stay the same",
	"enterForRequests":                      "Odea passes an open request on: its seat left the plan by an allowed change, its session left, or nobody answered in time; who receives it enters its thread",
	"enterStandingThreads":                  "Odea lets a seat into the threads of the plan",
	"notifySoleRemainingParticipant":        "Odea signals",
	"reencryptThreadsBatch":                 "changes the key, not the text",
	"replaceStandingThread":                 "the owner puts another thread in the place of an empty one",
	"removeEndedSessionParticipant":         "the session has ended",
	"removeOutsideAgents":                   "the owner keeps a thread of the plan to the crew",
	"removeOrgParticipationsAndAnnounceTx":  "the person has left the organisation",
	"removeTeamParticipationsAndAnnounceTx": "the person has left the team",
	"settleOlderReadBlocks":                 "writes down that an older block has no choice",
	"signalRelay":                           "Odea signals",
	"transferHandoffThread":                 "the successor takes the place of its predecessor",
}

type appFunction struct {
	writes, gestures, calls map[string]bool
}

func readAppFunctions(path string, src any) (map[string]appFunction, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		return nil, err
	}
	functions := map[string]appFunction{}
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction {
			continue
		}
		read := appFunction{writes: map[string]bool{}, gestures: map[string]bool{}, calls: map[string]bool{}}
		ast.Inspect(function, func(node ast.Node) bool {
			if selector, isSelector := node.(*ast.SelectorExpr); isSelector && strings.HasPrefix(selector.Sel.Name, "StructureGesture") {
				read.gestures[selector.Sel.Name] = true
			}
			call, isCall := node.(*ast.CallExpr)
			if !isCall {
				return true
			}
			method, isMethod := call.Fun.(*ast.SelectorExpr)
			if !isMethod {
				return true
			}
			if !isOnStores(method.X) {
				read.calls[method.Sel.Name] = true
				return true
			}
			if _, isGesture := gestureOfWrite[method.Sel.Name]; isGesture {
				read.writes[method.Sel.Name] = true
			}
			if method.Sel.Name == "CreateAction" {
				for _, kind := range actionTypesIn(call) {
					read.writes[kind] = true
				}
			}
			return true
		})
		functions[function.Name.Name] = read
	}
	return functions, nil
}

func isOnStores(expression ast.Expr) bool {
	store, isStore := expression.(*ast.SelectorExpr)
	if !isStore {
		return false
	}
	stores, isStores := store.X.(*ast.SelectorExpr)
	return isStores && stores.Sel.Name == "stores"
}

func actionTypesIn(call *ast.CallExpr) []string {
	var kinds []string
	ast.Inspect(call, func(node ast.Node) bool {
		if selector, isSelector := node.(*ast.SelectorExpr); isSelector && gestureOfAction[selector.Sel.Name] != "" {
			kinds = append(kinds, selector.Sel.Name)
		}
		return true
	})
	return kinds
}

func observes(functions map[string]appFunction, name, gesture string) bool {
	if functions[name].gestures[gesture] {
		return functions[name].calls["observeGesture"] || functions[name].calls["observeTowards"] || functions[name].calls["ObserveGesture"]
	}
	for called := range functions[name].calls {
		if strings.HasPrefix(called, "observe") && called != name && observes(functions, called, gesture) {
			return true
		}
	}
	return false
}

func unjudgedWrites(folder string, functions map[string]appFunction) (missing []string, known []string) {
	for name, function := range functions {
		for write := range function.writes {
			key := folder + "." + name + " " + write
			known = append(known, key)
			gesture := gestureOfWrite[write] + gestureOfAction[write]
			switch {
			case notJudged[key] != "", observes(functions, name, gesture):
			case observedByCaller[key].caller != "":
				if by := observedByCaller[key]; !observes(functions, by.caller, by.gesture) {
					missing = append(missing, key+": "+by.caller+" never gives "+by.gesture+" to the rule")
				}
			default:
				missing = append(missing, key+": "+gesture+" is never given to the rule")
			}
		}
	}
	return missing, known
}

func TestEveryGestureOfTheAppCallsTheRule(t *testing.T) {
	folders, err := filepath.Glob("../*")
	if err != nil {
		t.Fatal(err)
	}
	var known []string
	for _, folder := range folders {
		paths, err := filepath.Glob(filepath.Join(folder, "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		functions := map[string]appFunction{}
		for _, path := range paths {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			read, err := readAppFunctions(path, nil)
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			for name, function := range read {
				functions[name] = function
			}
		}
		missing, found := unjudgedWrites(filepath.Base(folder), functions)
		known = append(known, found...)
		for _, problem := range missing {
			t.Errorf("%s. Call observeGesture before the write, or say here why the gesture is not judged.", problem)
		}
	}
	if len(known) < 40 {
		t.Errorf("%d writes found, at least 40 are known: this test looks at the wrong place", len(known))
	}
	for key := range notJudged {
		if !slices.Contains(known, key) {
			t.Errorf("%s is listed as not judged and no longer exists", key)
		}
	}
	for key := range observedByCaller {
		if !slices.Contains(known, key) {
			t.Errorf("%s is listed as observed by its caller and no longer exists", key)
		}
	}
}

func functionsWritingGestures(path string, src any) (map[string]string, error) {
	file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
	if err != nil {
		return nil, err
	}
	writing := map[string]string{}
	for _, declaration := range file.Decls {
		function, isFunction := declaration.(*ast.FuncDecl)
		if !isFunction {
			continue
		}
		ast.Inspect(function, func(node ast.Node) bool {
			literal, isLiteral := node.(*ast.BasicLit)
			if !isLiteral || literal.Kind != token.STRING {
				return true
			}
			text, err := strconv.Unquote(literal.Value)
			if err != nil {
				return true
			}
			for what, pattern := range gestureSQL {
				if pattern.MatchString(text) {
					writing[function.Name.Name] = what
				}
			}
			return true
		})
	}
	return writing, nil
}

func TestACallerGivesTheGestureExpectedOfIt(t *testing.T) {
	const message = `package messaging
func (s *Service) createPostMessageRecord() { s.stores.Requests.CreateRequestStatus(1) }
func (s *Service) addPostAuthorParticipant() { s.stores.ParticipantWrites.AddParticipant(1) }
func (s *Service) postMessageInTx() {
	s.observeGesture(domain.AskGesture(domain.StructureGestureEnterThread))
	s.observeTowards(domain.AskGesture(domain.StructureGestureWake))
}`
	for name, tc := range map[string]struct{ cut, want string }{
		"both calls": {"", ""},
		"no wake-up": {"s.observeTowards(domain.AskGesture(domain.StructureGestureWake))",
			"messaging.createPostMessageRecord CreateRequestStatus: postMessageInTx never gives StructureGestureWake to the rule"},
		"no entry": {"s.observeGesture(domain.AskGesture(domain.StructureGestureEnterThread))",
			"messaging.addPostAuthorParticipant AddParticipant: postMessageInTx never gives StructureGestureEnterThread to the rule"},
	} {
		functions, err := readAppFunctions("sample.go", strings.Replace(message, tc.cut, "", 1))
		if err != nil {
			t.Fatal(err)
		}
		if missing, _ := unjudgedWrites("messaging", functions); strings.Join(missing, "\n") != tc.want {
			t.Errorf("%s: the guard sees %q, want %q", name, missing, tc.want)
		}
	}
}

func TestEveryGestureInSQLIsKnownToTheRule(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join(postgresFolder, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		writing, err := functionsWritingGestures(path, nil)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		for name, what := range writing {
			found[name] = true
			if gestureOfWrite[name] == "" && sqlOutsideTheGestures[name] == "" {
				t.Errorf("%s: %s %s, and no gesture is known for it. Add it to gestureOfWrite, or say why it is not a gesture.", path, name, what)
			}
		}
	}
	for name := range sqlOutsideTheGestures {
		if !found[name] {
			t.Errorf("%s is listed as outside the gestures and writes none any more", name)
		}
	}
	for name := range gestureOfWrite {
		if !found[name] && name != "MarkDeckReady" {
			t.Errorf("%s is listed as the write of a gesture and writes none any more", name)
		}
	}
}

func TestTheGuardSeesAForgottenGesture(t *testing.T) {
	functions, err := readAppFunctions("sample.go", `package sample
func (s *Service) forgets() { s.stores.Lifecycle.CloseThread(1) }
func (s *Service) judges() { s.observeGesture(domain.StructureGestureCloseThread); s.stores.Lifecycle.CloseThread(1) }
func (s *Service) judgesAnother() { s.observeGesture(domain.StructureGestureReopenThread); s.stores.Lifecycle.CloseThread(1) }
func (s *Service) launches() { s.stores.Launches.CreateAction(domain.Action{Type: domain.ActionTypeSessionSpawn}) }
func (s *Service) ends() { s.stores.Launches.CreateAction(domain.Action{Type: domain.ActionTypeSessionTerminate}) }
func (s *Service) observeClosing() { s.observeGesture(domain.StructureGestureCloseThread) }
func (s *Service) judgesThroughAHelper() { s.observeClosing(); s.stores.Lifecycle.CloseThread(1) }
`)
	if err != nil {
		t.Fatal(err)
	}
	missing, _ := unjudgedWrites("sample", functions)
	slices.Sort(missing)
	want := []string{
		"sample.forgets CloseThread: StructureGestureCloseThread is never given to the rule",
		"sample.judgesAnother CloseThread: StructureGestureCloseThread is never given to the rule",
		"sample.launches ActionTypeSessionSpawn: StructureGestureLaunchSession is never given to the rule",
	}
	if !slices.Equal(missing, want) {
		t.Errorf("the guard sees %q, want %q", missing, want)
	}
	writing, err := functionsWritingGestures("sample.go", "package sample\nfunc renames() { exec(`UPDATE threads SET subject = $1 WHERE id = $2`) }\nfunc reads() { exec(`SELECT 1 FROM threads`) }")
	if err != nil || len(writing) != 1 || writing["renames"] == "" {
		t.Errorf("the guard of the SQL sees %v (%v), want renames only", writing, err)
	}
}
