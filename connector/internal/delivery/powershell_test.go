package delivery

import (
	"strings"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/pyjson"
)

// Under PowerShell, the suggested reply goes through --fichier; a pipe turns
// accents into "?" there.
func TestUnderPowerShell(t *testing.T) {
	for _, x := range []struct {
		goos, shell string
		yes         bool
	}{
		{"windows", "", true}, {"windows", "powershell", true}, {"windows", `C:\Windows\System32\WindowsPowerShell\v1.0\PowerShell.exe`, true},
		{"windows", "pwsh", true}, {"windows", `C:\Program Files\Git\bin\bash.exe`, false}, {"windows", "bash", false},
		{"linux", "", false}, {"linux", "/usr/bin/bash", false}, {"darwin", "/bin/zsh", false},
	} {
		if UnderPowerShell(x.goos, x.shell) != x.yes {
			t.Errorf("%s %q : %v attendu", x.goos, x.shell, x.yes)
		}
	}
}

// A shell without pid (cursor-agent on Windows): the shell leaves, not a
// zero pid.
func TestDeclarationShellWithoutPID(t *testing.T) {
	o := &fakeTool{name: "cursor-agent", fields: func(contract.Signal) contract.ToolFields {
		return contract.ToolFields{Shell: "powershell"}
	}}
	body := DeclarationBody(contract.Signal{Tool: "cursor-agent", Key: "cursor-1", Cwd: "C:/d"}, "d",
		contract.System{OS: "windows"}, o)
	if body.Has("pid") {
		t.Errorf("pid envoyé : %v", body.Get("pid"))
	}
	if sy := pyjson.Obj(body.Get("system")); sy == nil || sy.Get("shell") != "powershell" {
		t.Errorf("systeme : %v", body.Get("system"))
	}
}

func TestReplyUnderPowerShell(t *testing.T) {
	m := Message{Kind: "message", ID: "12", Thread: "230", Author: "emma@odea", Content: "Bonjour"}
	ps := FormatFor(m, false, true, "commande", true)
	if !strings.HasSuffix(ps, "\nAnswer in the thread, without a pipe (PowerShell): the text in a UTF-8 file, then "+
		"odea write 230 --text-file <path> — one line is enough, before any work; end your turn with \"Done.\"\nA question or a choice for them: odea ask.") || strings.Contains(ps, "<<'EOF'") {
		t.Errorf("PowerShell : %q", ps)
	}
	if Format(m, false, true, "commande") != FormatFor(m, false, true, "commande", false) ||
		!strings.Contains(Format(m, false, true, "commande"), "odea write 230 <<'EOF' … EOF") {
		t.Error("hors PowerShell : le heredoc d'avant")
	}
}

// The footer of a human's message reminds of the question card; not that of
// an agent's message, nor of a message without a footer.
func TestQuestionReminderHumanFooter(t *testing.T) {
	h := Message{Kind: "message", ID: "12", Thread: "230", Author: "emma@odea", Content: "Bonjour"}
	if !strings.HasSuffix(Format(h, false, true, "commande"), "\nA question or a choice for them: odea ask.") {
		t.Error("commande : rappel absent")
	}
	if !strings.HasSuffix(Format(h, false, true, "api"),
		"\nA question or a choice for them: POST /api/v3/threads/230/messages with request.question.") {
		t.Error("api : rappel absent")
	}
	a := h
	a.Author = "bob@host"
	if strings.Contains(Format(a, false, true, "commande"), "odea ask") {
		t.Error("message d'agent : rappel inattendu")
	}
	legacy := h
	legacy.Author = "emma@agora"
	outLegacy := Format(legacy, false, true, "commande")
	if strings.Contains(outLegacy, "odea ask") {
		t.Error("legacy @agora suffix without AuthorType must not trigger human reminder")
	}
	if !strings.Contains(outLegacy, "[Odea thread 230 · msg 12] emma@agora\nBonjour") {
		t.Errorf("message body must still be delivered intact: %q", outLegacy)
	}
	if strings.Contains(Format(h, false, false, "commande"), "odea ask") {
		t.Error("sans pied : rappel inattendu")
	}
}

// The guest of a gateway carries `agent_type` = "guest" (or legacy "invite"):
// no card reminder, the instruction to answer them in plain words.
func TestGatewayGuestReminder(t *testing.T) {
	for _, guestType := range []string{GuestType, "invite"} {
		i := Message{Kind: "message", ID: "12", Thread: "230", Author: "Jean (invité)@gateway",
			AuthorType: guestType, Content: "Bonjour"}
		f := Format(i, false, true, "commande")
		if strings.Contains(f, "A question or a choice for them") || !strings.HasSuffix(f, GuestReminder) {
			t.Errorf("invité (%s) : %q", guestType, f)
		}
	}
	for _, humanType := range []string{"human", "humain"} {
		h := Message{Kind: "message", ID: "12", Thread: "230", Author: "emma@odea",
			AuthorType: humanType, Content: "Bonjour"}
		if !strings.HasSuffix(Format(h, false, true, "commande"), "\nA question or a choice for them: odea ask.") {
			t.Errorf("human typed (%s) : rappel absent", humanType)
		}
	}
}

// Normalize + FormatFor still delivers a human message even when AuthorType is
// unrecognized or omitted (simulating an older connector reading @odea).
func TestHumanDeliveryPreservedWithoutTypeMatch(t *testing.T) {
	raw, err := pyjson.Load([]byte(`{
		"kind": "message",
		"cursor": "201.0",
		"message": {
			"id": 201,
			"kind": "message",
			"thread": {"id": 9, "subject": "Check"},
			"author": {"handle": "emma@odea", "agent_type": "human"},
			"content": "Please proceed.",
			"created_at": "2026-12-20T10:00:00Z"
		}
	}`))
	if err != nil {
		t.Fatal(err)
	}
	m, err := Normalize(pyjson.Obj(raw))
	if err != nil {
		t.Fatal(err)
	}
	if m.Author != "emma@odea" || m.AuthorType != "human" {
		t.Fatalf("Normalize() = (%q, %q), want (emma@odea, human)", m.Author, m.AuthorType)
	}
	out := FormatFor(m, true, true, "commande", false)
	if !strings.HasPrefix(out, "[Odea \"Check\" (thread 9) · msg 201] emma@odea\nPlease proceed.") {
		t.Fatalf("unexpected formatted header/body: %q", out)
	}
	if !strings.HasSuffix(out, "\nA question or a choice for them: odea ask.") {
		t.Fatalf("missing odea ask footer: %q", out)
	}
}
