package operations

import (
	"encoding/json"
	"runtime"
	"strings"
	"time"

	"odea/connector/internal/grammar"
	"odea/connector/internal/local"
	"odea/shared/apiv3"
)

const (
	Huge             = int64(1) << 62
	BreadcrumbPages  = 5
	BreadcrumbsShown = 15
)

type Operations struct {
	raw          RawCall
	ident        *local.Identification
	sid          int64
	g            *grammar.Grammar
	download     Download
	depositFile  Deposit
	wakeupLines  func() []string
	localMetric  func() (canMeasure bool, metric apiv3.SessionMetricsView)
	blockCache   *BlockVersionCache
	location     func() *time.Location
	clock        func() time.Time
	startProgram programStarter
	asciiJSON    bool
}

func (g *Operations) tzLocation() *time.Location {
	if g != nil && g.location != nil {
		if loc := g.location(); loc != nil {
			return loc
		}
	}
	return Paris
}

func (g *Operations) nowTime() time.Time {
	if g != nil && g.clock != nil {
		return g.clock()
	}
	return time.Now()
}

func (g *Operations) hm(iso string) string { return HM(iso, g.tzLocation()) }

func (g *Operations) humanTime(value string) string { return HumanTime(value, g.tzLocation()) }

func NewOnes(raw RawCall, ident *local.Identification, g *grammar.Grammar) *Operations {
	return &Operations{raw: raw, ident: ident, sid: ident.SessionID, g: g, startProgram: execProgram, asciiJSON: runtime.GOOS == "windows"}
}

type A = grammar.Args

type action func(g *Operations, a A, text *string) (Output, error)

var Table = map[string]action{
	"threads": (*Operations).threads, "thread": (*Operations).thread, "read": (*Operations).read,
	"message": (*Operations).message,
	"write":   (*Operations).write, "delete": (*Operations).hide,
	"hide": (*Operations).hide, "unhide": (*Operations).unhide,
	"react": (*Operations).react, "secret": (*Operations).secret, "secret-use": (*Operations).secretUse, "feedback": (*Operations).feedback,
	"request": (*Operations).ask, "ask": (*Operations).question,
	"requests": (*Operations).requests, "show-request": (*Operations).requested, "status": (*Operations).status,
	"withdraw-request": (*Operations).withdrawRequest, "agreement": (*Operations).agreement,
	"take": (*Operations).take, "release": (*Operations).release,
	"open": (*Operations).open, "invite": (*Operations).invite, "remove": (*Operations).remove,
	"leave": (*Operations).leave,
	"join":  (*Operations).join, "request-join": (*Operations).askEntry,
	"reject-join": (*Operations).rejectEntry,
	"close":       (*Operations).shut, "reopen": (*Operations).reopen, "rename": (*Operations).rename,
	"access": (*Operations).access, "gateway": (*Operations).gateway,
	"mute": (*Operations).mute, "goal": (*Operations).goal,
	"steps":     (*Operations).steps,
	"decisions": (*Operations).decisions, "decide": (*Operations).decide, "mandate": (*Operations).mandate,
	"search": (*Operations).search, "recall": (*Operations).recall,
	"wake": (*Operations).wakeup, "wakes": (*Operations).wakes, "remove-wake": (*Operations).removeWake,
	"pause-wake": (*Operations).pauseWake, "resume-wake": (*Operations).resumeWake,
	"doc": (*Operations).doc, "file": (*Operations).fileCmd,
	"documents": (*Operations).documents, "document": (*Operations).document, "deposit": (*Operations).deposit,
	"attachment": (*Operations).attachment, "attach": (*Operations).joinPath, "display": (*Operations).display,
	"delete-file":  (*Operations).archiveFile,
	"archive-file": (*Operations).archiveFile, "restore-file": (*Operations).restoreFile,
	"archive-document": (*Operations).archiveDoc, "restore-document": (*Operations).restoreDoc,
	"pin-document": (*Operations).pinDoc, "unpin-document": (*Operations).unpinDoc,
	"deck": (*Operations).work, "travail": (*Operations).work,
	"block": (*Operations).block, "proposal": (*Operations).proposal,
	"whoami": (*Operations).self, "role": (*Operations).role, "presence": (*Operations).presence,
	"welcome": (*Operations).sheet, "context": (*Operations).context, "capabilities": (*Operations).capabilities,
	"effort": (*Operations).effort,
	"pulse":  (*Operations).pulse, "signal": (*Operations).sign, "breadcrumbs": (*Operations).breadcrumbs,
	"machines": (*Operations).machines, "spawn": (*Operations).launch, "terminate": (*Operations).finish,
	"deliver":         (*Operations).deliver,
	"accept-tool":     (*Operations).acceptTool,
	"entrust-key":     (*Operations).entrustKey,
	"propose-setting": (*Operations).proposeSetting,
	"handoff":         (*Operations).handoff, "handoff-note": (*Operations).handoffNote,
	"projects": (*Operations).projects, "who-handles": (*Operations).whoHandles,
	"usage": (*Operations).usageCmd, "structure": (*Operations).structure, "crew": (*Operations).crew,
}

type OperationError struct{ Type string }

func (e *OperationError) Error() string { return e.Type }

func (g *Operations) sendRuntime(method, path string, body any, dst any) (json.RawMessage, error) {
	_, answer, err := answeredRuntime[struct{}](g, method, path, body)
	if err != nil {
		return nil, err
	}
	if dst != nil {
		_ = decodeRawJSON(answer, dst)
	}
	return answer, nil
}

func usage(why, what string) error {
	return &local.LocalRefusal{Code: "usage", Why: why, WhatToDo: what}
}

func attached(l []string) string { return strings.Join(l, "\n") }
