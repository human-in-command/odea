package internal_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode"
)

var readingVerbs = []string{
	"Get", "List", "Load", "Lookup", "Find", "Is", "Has", "Can", "Count", "Read",
	"Check", "Require", "Validate", "Build", "Parse", "Publish", "Notify", "Wake",
	"Collect", "Ensure",
}

var readingMethods = []string{
	"ActiveSSEStreams",
	"AnsweredDecks",
	"AttachmentTokenSecret",
	"AuthSessionState",
	"AuthorizeThreadRead",
	"AutoAnswerDepartures",
	"AutoAnswerSettings",
	"ComputeThreadsWorkingState",
	"DeckBlockStats",
	"DeckExit",
	"DeckOnScreen",
	"DeckPreviewOf",
	"DeckReadState",
	"DeckReadStates",
	"DeckReadings",
	"DeckRemarkCounts",
	"DeckRoundRemarks",
	"DeckTurn",
	"DeckTurns",
	"DeckUnsent",
	"DeckVersionView",
	"DownloadAttachment",
	"DownloadAttachmentByToken",
	"EffectivePasskeyRPID",
	"FilterReadableThreadIDs",
	"ForYouHistory",
	"LaunchConsentCards",
	"LaunchMachineFacts",
	"LaunchOffers",
	"PasskeysAvailable",
	"PublishedPublicKey",
	"PulseForeignSessionsVisible",
	"QueryCommandUsage",
	"QueryConductWindow",
	"ReadyCheck",
	"RecentThreadDecisionsCursor",
	"RequestedSessionLevels",
	"ResolveActor",
	"ResolveDeckIDInThread",
	"ResolveParentRemarkAnchor",
	"ResolveSessionSpacesForUsage",
	"ResolveUIPostRecipient",
	"ServedVersionForMachine",
	"Snapshot",
	"ThreadSubject",
	"VerifyThreadLaunchAccess",
	"VersionsReadUnderADraft",
}

var controllerWriteCeilings = map[string]int{
	"auth.handlePasskeyLoginVerify":                3,
	"auth.handlePasskeyRegister":                   2,
	"auth.handlePasskeyRegisterOptions":            2,
	"content.addBlockRemark":                       2,
	"content.addDeckRemark":                        2,
	"content.handleAcceptProposal":                 2,
	"content.handleActivateGateway":                2,
	"content.handleAddBlockRemark":                 2,
	"content.handleAddDeckRemark":                  2,
	"content.handleArchiveDeck":                    3,
	"content.handleCreateBlockProposal":            3,
	"content.handleRejectProposal":                 2,
	"content.handleSetBlockStatus":                 2,
	"content.handleSetDeckAudience":                2,
	"content.handleUIAddBlockRemark":               2,
	"content.handleUIAddDeckRemark":                2,
	"content.handleUICorrectBlock":                 2,
	"content.handleUIDeckFeedback":                 2,
	"content.handleUISetBlockStatus":               2,
	"content.setBlockStatus":                       2,
	"messaging.handleCreateRequest":                3,
	"messaging.handlePostMessage":                  3,
	"messaging.handlePostReaction":                 2,
	"orchestration.handleConnectorActivity":        3,
	"orchestration.handleConnectorSessionsMetrics": 3,
	"orchestration.handleLaunchNewThreadSession":   2,
	"orchestration.handleLaunchThreadSession":      2,
	"ui.HandleUIEvents":                            6,
	"ui.HandleUIMachinesBrowse":                    2,
	"ui.HandleUITelemetry":                         2,
	"ui.handleUICreateAvailability":                2,
	"ui.handleUIPatchAvailability":                 2,
}

type handlerFunc struct {
	controller bool
	writes     []string
	calls      []string
}

func startsWithVerb(name string, verbs []string) bool {
	return slices.ContainsFunc(verbs, func(verb string) bool {
		rest, found := strings.CutPrefix(name, verb)
		return found && (rest == "" || unicode.IsUpper(rune(rest[0])))
	})
}

func changesState(method string) bool {
	return !startsWithVerb(method, readingVerbs) && !slices.Contains(readingMethods, method)
}

func dependencyCall(fun *ast.SelectorExpr, recv string) string {
	inner, ok := fun.X.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	if inner.Sel.Name == "deps" && isIdent(inner.X, recv) {
		return fun.Sel.Name
	}
	root, ok := inner.X.(*ast.SelectorExpr)
	if !ok || root.Sel.Name != "deps" || !isIdent(root.X, recv) {
		return ""
	}
	switch inner.Sel.Name {
	case "Logger", "Clock", "ThumbCache":
		return ""
	}
	return inner.Sel.Name + "." + fun.Sel.Name
}

func hasHTTPParams(decl *ast.FuncDecl) bool {
	var writer, request bool
	for _, param := range decl.Type.Params.List {
		kind := param.Type
		if star, ok := kind.(*ast.StarExpr); ok {
			kind = star.X
		}
		if selector, ok := kind.(*ast.SelectorExpr); ok && isIdent(selector.X, "http") {
			writer = writer || selector.Sel.Name == "ResponseWriter"
			request = request || selector.Sel.Name == "Request"
		}
	}
	return writer && request
}

func readHandlerFunc(decl *ast.FuncDecl) handlerFunc {
	recv := ""
	if decl.Recv != nil && len(decl.Recv.List[0].Names) == 1 {
		recv = decl.Recv.List[0].Names[0].Name
	}
	out := handlerFunc{controller: hasHTTPParams(decl)}
	ast.Inspect(decl.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fun := call.Fun.(type) {
		case *ast.Ident:
			out.calls = append(out.calls, fun.Name)
		case *ast.SelectorExpr:
			if recv != "" && isIdent(fun.X, recv) {
				out.calls = append(out.calls, fun.Sel.Name)
				return true
			}
			method := dependencyCall(fun, recv)
			if method != "" && changesState(method[strings.LastIndex(method, ".")+1:]) {
				out.writes = append(out.writes, method)
			}
		}
		return true
	})
	return out
}

func writingCalls(funcs map[string]handlerFunc, name string) []string {
	var writes []string
	seen := map[string]bool{}
	var visit func(string)
	visit = func(current string) {
		fn, ok := funcs[current]
		if !ok || seen[current] {
			return
		}
		seen[current] = true
		writes = append(writes, fn.writes...)
		for _, next := range fn.calls {
			visit(next)
		}
	}
	visit(name)
	return writes
}

func controllerWrites(root string) (map[string][]string, error) {
	packages := map[string]map[string]handlerFunc{}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return walkErr
		}
		file, err := parser.ParseFile(token.NewFileSet(), p, nil, 0)
		if err != nil {
			return err
		}
		dir := filepath.Base(filepath.Dir(p))
		if packages[dir] == nil {
			packages[dir] = map[string]handlerFunc{}
		}
		for _, decl := range file.Decls {
			if fn, ok := decl.(*ast.FuncDecl); ok && fn.Body != nil {
				packages[dir][fn.Name.Name] = readHandlerFunc(fn)
			}
		}
		return nil
	})
	out := map[string][]string{}
	for dir, funcs := range packages {
		for name, fn := range funcs {
			if fn.controller {
				out[dir+"."+name] = writingCalls(funcs, name)
			}
		}
	}
	return out, err
}

func TestControllersWriteOnce(t *testing.T) {
	t.Parallel()
	root, err := repositoryRoot()
	if err != nil {
		t.Fatal(err)
	}
	controllers, err := controllerWrites(filepath.Join(root, "server", "internal", "adapters", "httpapi"))
	if err != nil {
		t.Fatalf("scan controllers: %v", err)
	}
	for name, writes := range controllers {
		ceiling := max(controllerWriteCeilings[name], 1)
		if len(writes) > ceiling {
			t.Errorf("%s makes %d writing calls (%s), ceiling %d: move them into one service method (#2907)",
				name, len(writes), strings.Join(writes, ", "), ceiling)
		}
	}
	for name, ceiling := range controllerWriteCeilings {
		if got := len(controllers[name]); got < ceiling {
			t.Errorf("%s now makes %d writing calls: lower its ceiling of %d in controllerWriteCeilings", name, got, ceiling)
		}
	}
}

func TestControllerWriteGuardCountsThroughHelpers(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	source := `package sample

import "net/http"

func (h *Handler) handle(w http.ResponseWriter, r *http.Request) {
	h.load(r)
	h.deps.Content.SaveThing(r.Context())
	h.wake(r)
}

func (h *Handler) load(r *http.Request) { h.deps.Content.GetThing(r.Context()) }

func (h *Handler) wake(r *http.Request) {
	h.deps.Logger.Warn("x")
	h.deps.Publish(r.Context())
	h.deps.Content.WarnAuthor(r.Context())
}
`
	if err := os.WriteFile(filepath.Join(root, "sample.go"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := controllerWrites(root)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"Content.SaveThing", "Content.WarnAuthor"}
	writes := got[filepath.Base(root)+".handle"]
	if !slices.Equal(writes, want) {
		t.Fatalf("writes = %v, want %v", writes, want)
	}
}
