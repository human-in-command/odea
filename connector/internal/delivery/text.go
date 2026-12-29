// Package delivery is the delivery of messages by the machine's connector
// (formerly `agora_livraison.py`, ported as it was, function by function;
// the texts served to the agents are in English).
//
// A single stream per machine: the connector waits for ALL the sessions it
// serves (`POST /api/v3/connector/wait`), drops off each message through the
// delivery the tool's adapter opened for the session (`Delivery.Deliver`),
// then acknowledges in batches (`POST /api/v3/connector/acks`). The cursors stay
// at Odea's: a connector stopped then resumed loses nothing (at most, what
// was dropped off and not yet acknowledged is dropped off once more).
//
// The welcome (`Welcome`): what the hook shims send to the service
// (`demarrer`); the service declares the session with the machine's
// token, reads the welcome sheet and hands it over to the Deliverer. The hook
// shim reads no token.
package delivery

import (
	"fmt"
	"odea/shared/apiv3"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type MessagePurpose struct {
	ForMe       *bool
	Handle      string
	Name        string
	SessionCode string
	SessionName string
}

type MessageExternal struct {
	Name string
	Team string
}

type MessageAnnouncement struct {
	TeamName string
	State    string
	Line     string
}

type MessageRequest struct {
	Present      bool
	ForMe        bool
	Targets      []string
	Announcement *MessageAnnouncement
}

type MessageFile struct {
	ID   string
	Name string
}

// Message: a normalized mailbox element (`normaliser`). Missing fields are ""
// (and nil for Request, For, External, Files).
type Message struct {
	Kind           string
	Cursor         string
	ID             string
	Thread         string
	Subject        string
	Author         string
	Code           string
	Role           string
	Content        string
	CreatedAt      string
	Request        *MessageRequest
	For            *MessagePurpose
	External       *MessageExternal
	Files          []MessageFile
	System         bool
	CarriesAnswer  bool
	BreadcrumbKind string
	// AuthorType: the author's `agent_type` ("human", "guest"…); empty when
	// Odea does not serve it.
	AuthorType string
	// ReplyTo: explicit parent message ID when the message replies to another
	// message (0 for plain free messages).
	ReplyTo int64
	// ReplyFile: the file of that message the reply answers, nil for none.
	ReplyFile *apiv3.ReplyFile
	// AnsweredRequest: true when ReplyTo points to a question card whose
	// request has been answered.
	AnsweredRequest bool
	AnswerProgress  *apiv3.DeliveryAnswerProgress
}

// LineFor follows `ligne_pour`: the "for" of a message.
func LineFor(purpose *MessagePurpose) string {
	if purpose == nil {
		return ""
	}
	if purpose.ForMe != nil && *purpose.ForMe {
		return " · for you"
	}
	handle := purpose.Handle
	if handle == "" {
		handle = purpose.Name
	}
	if handle == "" {
		handle = "?"
	}
	if purpose.SessionCode != "" {
		handle += "#" + purpose.SessionCode
	}
	who := handle
	if purpose.SessionName != "" {
		who = "\"" + purpose.SessionName + "\" (" + handle + ")"
	}
	end := ""
	if purpose.ForMe != nil && !*purpose.ForMe {
		end = ", not for you"
	}
	return " · for " + who + end
}

// ExternalLine: the "external" mark of a message written by a user or by
// another owner's agent — "· external (<name>, <team>)". Nothing when Odea
// does not serve it.
func ExternalLine(ext *MessageExternal) string {
	if ext == nil {
		return ""
	}
	who := ext.Name
	if who == "" {
		who = "?"
	}
	if ext.Team != "" {
		who += ", " + ext.Team
	}
	return " · external (" + who + ")"
}

// AnnouncementLine: "· announcement to the whole team <team> — to take" (or
// "— taken by <name>": the line is Odea's).
func AnnouncementLine(an *MessageAnnouncement) string {
	if an == nil {
		return " · announcement to the whole team ? — ?"
	}
	name := an.TeamName
	if name == "" {
		name = "?"
	}
	line := an.Line
	if line == "" {
		line = "?"
	}
	return " · announcement to the whole team " + name + " — " + line
}

// ReplyLine formats the reply marker in a delivered message header:
// " · reply to #<id> (card answered)" when answering a question card,
// " · reply to #<id>" for an explicit reply, or "" for a plain free message.
func ReplyLine(replyTo int64, answeredRequest bool) string {
	return ReplyLineWithProgress(replyTo, answeredRequest, nil)
}

func ReplyLineWithProgress(replyTo int64, answeredRequest bool, progress *apiv3.DeliveryAnswerProgress) string {
	if replyTo <= 0 {
		if answeredRequest {
			return " · " + answeredCardLabel(progress)
		}
		return ""
	}
	line := " · reply to #" + strconv.FormatInt(replyTo, 10)
	if answeredRequest {
		line += " (" + answeredCardLabel(progress) + ")"
	}
	return line
}

func answeredCardLabel(progress *apiv3.DeliveryAnswerProgress) string {
	if progress == nil {
		return "card answered"
	}
	base := fmt.Sprintf("card answered: %d/%d", progress.AnsweredCount, progress.ExpectedCount)
	if len(progress.Missing) > 0 {
		return base + ", waiting for " + strings.Join(progress.Missing, ", ")
	}
	return base + ", all answers in"
}

// ReplyFileLabel names the file a reply answers, after the reply marker:
// ` · image 2/5 "11-scene.png" (#12084)`, or "" for none.
func ReplyFileLabel(f *apiv3.ReplyFile) string {
	if f == nil || f.ID <= 0 {
		return ""
	}
	kind := "file"
	if strings.HasPrefix(f.ContentType, "image/") {
		kind = "image"
	}
	return fmt.Sprintf(" · %s %d/%d \"%s\" (#%d)", kind, f.Rank, f.Total, strings.Join(strings.Fields(f.Name), " "), f.ID)
}

// UnderPowerShell (like `systeme.sous_powershell` on the Odea side): is the
// session writing from PowerShell? Its shell says so; on Windows, an
// undeclared shell is too (Cursor, IDE and CLI).
func UnderPowerShell(goos, shell string) bool {
	name := strings.TrimSpace(shell)
	if name == "" {
		return goos == "windows"
	}
	name = strings.ToLower(filepath.Base(strings.ReplaceAll(name, `\`, "/")))
	name = strings.TrimSuffix(name, ".exe")
	return name == "powershell" || name == "pwsh"
}

// NoReply: the last line of a dropped system line, the one the trail
// already uses, with the walkie-talkie sign-off word (the rules of the
// welcome sheet say the same).
const NoReply = "No answer expected — end your turn with the single word \"Done.\""

const requestNotForYouFooter = "No action expected from you — end your turn with \"Done.\""

func requestFooter(thread, msgID, access string, powershell bool) string {
	switch {
	case access == "commande" && powershell:
		return "If the work will take time: odea status " + msgID + " in_progress [--eta <min>]\n" +
			"To answer and close the request (PowerShell, UTF-8 file): odea write " + thread + " --reply-to " + msgID + " --text-file <path> — then end your turn with \"Done.\""
	case access == "commande":
		return "If the work will take time: odea status " + msgID + " in_progress [--eta <min>]\n" +
			"To answer and close the request: odea write " + thread + " --reply-to " + msgID + " <<'EOF' … EOF — then end your turn with \"Done.\""
	default:
		return "If the work will take time: POST /api/v3/requests/" + msgID + "/status {\"state\": \"in_progress\"}\n" +
			"To answer and close the request: POST /api/v3/threads/" + thread + "/messages {\"content\": \"…\", \"reply_to\": " + msgID + "} (X-Odea-Token headers of the token file + X-Odea-Session) — then end your turn with \"Done.\""
	}
}

func answerFooter(thread, access string, powershell bool) string {
	how := "POST /api/v3/threads/" + thread + "/messages"
	switch {
	case access == "commande" && powershell:
		how = "odea write " + thread + " --text-file <path>"
	case access == "commande":
		how = "odea write " + thread + " <<'EOF' … EOF"
	}
	return "Say in the thread what you do with it: " + how + " — then end your turn with \"Done.\""
}

// Format follows `formater`: the text dropped into the session for a
// message (or a trail entry). `acces`: `api` or `commande`.
func Format(m Message, topic, footer bool, access string) string {
	return FormatFor(m, topic, footer, access, false)
}

// FormatFor: Format, and under PowerShell the reply through `--text-file`
// — PowerShell 5.1 turns accents into "?" in a pipe.
func FormatFor(m Message, topic, footer bool, access string, powershell bool) string {
	if m.Kind == "ariane" {
		where := ""
		if m.Thread != "" {
			where = " — thread " + m.Thread
			if m.Subject != "" {
				where = " — \"" + m.Subject + "\" (thread " + m.Thread + ")"
			}
		}
		// The notice's ID leads, in ASCII, before any non-ASCII character: the
		// wake-up proof looks for the first ASCII run of the text in the transcript
		// (markerOf), and a header cut at "·" would be the same for every notice.
		return "[Odea Ariane thread " + m.ID + "] " + m.BreadcrumbKind + " — " + m.Author + ExternalLine(m.External) +
			where + "\n" + m.Content
	}
	requested := ""
	var notice *MessageAnnouncement
	if m.Request != nil && m.Request.Present {
		notice = m.Request.Announcement
		switch {
		case notice != nil:
			requested = AnnouncementLine(notice)
		case !m.Request.ForMe && len(m.Request.Targets) > 0 && m.For == nil:
			requested = " · request for " + strings.Join(m.Request.Targets, ", ") + " (not for you)"
		case !m.Request.ForMe:
			requested = " · request"
		case access == "commande":
			requested = " · request (odea status " + m.ID + " in_progress|done)"
		default:
			requested = " · request (POST /api/v3/requests/" + m.ID + "/status)"
		}
	}
	sender := m.Author
	if m.Code != "" {
		sender += "#" + m.Code
	}
	if m.Role != "" {
		sender += " \"" + m.Role + "\""
	}
	// The subject, when the session has not seen the thread yet: the reader
	// meets a name, and the code sits where a command takes it.
	where := "thread " + m.Thread
	if topic && m.Subject != "" {
		where = "\"" + m.Subject + "\" (thread " + m.Thread + ")"
	}
	response := ""
	switch {
	case m.System && m.CarriesAnswer:
		response = "\n" + answerFooter(m.Thread, access, powershell)
	case m.System:
		// a system line (entry, exit, spawn…) calls for nothing — the
		// trail's formula.
		response = "\n" + NoReply
	case !footer:
	case notice != nil && notice.State == "open":
		// the listening liaison judges whether it is concerned; otherwise,
		// it stays silent.
		take := "POST /api/v3/requests/" + m.ID + "/take"
		if access == "commande" {
			take = "odea take " + m.ID
		}
		response = "\nIf it concerns you: " + take + " (a single session takes it); otherwise, do " +
			"not answer in the thread and end your turn with \"Done.\""
	case m.Request != nil && m.Request.Present && m.Request.ForMe && notice == nil:
		response = "\n" + requestFooter(m.Thread, m.ID, access, powershell)
	case m.Request != nil && m.Request.Present && !m.Request.ForMe && len(m.Request.Targets) > 0 && notice == nil && m.For == nil:
		response = "\n" + requestNotForYouFooter
	case access == "commande" && powershell:
		response = "\nAnswer in the thread, without a pipe (PowerShell): the text in a UTF-8 file, then odea write " +
			m.Thread + " --text-file <path> — one line is enough, before any work; end your turn with \"Done.\""
	case access == "commande":
		response = "\nAnswer in the thread: odea write " + m.Thread + " <<'EOF' … EOF " +
			"— one line is enough, before any work; end your turn with \"Done.\""
	default:
		response = "\nAnswer in the thread: POST /api/v3/threads/" + m.Thread + "/messages " +
			`{"content": "…"} (X-Odea-Token headers of the token file + ` +
			"X-Odea-Session) — one line is enough, before any work; end your turn with \"Done.\""
	}
	if response != "" && !m.System && notice == nil {
		if isGuest(m) {
			response += GuestReminder
		} else if isHuman(m) {
			response += questionReminder(m.Thread, access)
		}
	}
	return "[Odea " + where + " · msg " + m.ID + "] " + sender +
		ExternalLine(m.External) + LineFor(m.For) + requested + ReplyLineWithProgress(m.ReplyTo, m.AnsweredRequest, m.AnswerProgress) + ReplyFileLabel(m.ReplyFile) +
		withFiles(m, access) + response
}

func formatFileLine(thread, access, id, name string) string {
	read := "GET /api/v3/threads/" + thread + "/attachments/" + id
	if access == "commande" {
		read = "odea file " + thread + " " + id
	}
	return "\nFile \"" + strings.Join(strings.Fields(name), " ") + "\" (#" + id + ") — to read it: " + read
}

// withFiles: the text of a message, then one line per file, with how to read
// it. A message may hold nothing but files.
func withFiles(m Message, access string) string {
	text := ""
	if m.Content != "" || len(m.Files) == 0 {
		text = "\n" + m.Content
	}
	for _, f := range m.Files {
		text += formatFileLine(m.Thread, access, f.ID, f.Name)
	}
	return text
}

// GuestType: the `agent_type` of the guest of a code gateway.
const GuestType = "guest"

// GuestReminder: the guest receives neither card nor structured question; one
// answers them in plain words in the thread.
const GuestReminder = "\nThis is a guest by code (gateway): no odea ask, they would not see it — answer them in plain words in the thread."

func isGuest(m Message) bool {
	return m.AuthorType == GuestType
}

// isHuman: the author is a human. Their `agent_type` when Odea serves it
// ("human"); otherwise their address `<name>@odea`.
func isHuman(m Message) bool {
	if m.AuthorType != "" {
		return m.AuthorType == "human"
	}
	return strings.HasSuffix(m.Author, "@odea")
}

// questionReminder: on a human's message, the question or choice for them goes
// through the question card, not through a message in the thread.
func questionReminder(thread, access string) string {
	if access == "commande" {
		return "\nA question or a choice for them: odea ask."
	}
	return "\nA question or a choice for them: POST /api/v3/threads/" + thread + "/messages with request.question."
}

var reCursor = regexp.MustCompile(`^(\d{1,18})\.(\d{1,18})$`)

// CursorMark follows `curseur`: `<msg>.<ariane>` → (msg, ariane), ok.
func CursorMark(c string) (int64, int64, bool) {
	r := reCursor.FindStringSubmatch(strings.TrimSpace(c))
	if r == nil {
		return 0, 0, false
	}
	a, _ := strconv.ParseInt(r[1], 10, 64)
	b, _ := strconv.ParseInt(r[2], 10, 64)
	return a, b, true
}

// Further follows `plus_loin`: the more advanced of two cursors ("": None).
func Further(a, b string) string {
	a1, a2, oka := CursorMark(a)
	b1, b2, okb := CursorMark(b)
	if !oka {
		if okb {
			return b
		}
		return a
	}
	if !okb {
		return a
	}
	if a1 > b1 || (a1 == b1 && a2 >= b2) {
		return a
	}
	return b
}

// AnnounceOutage follows `annonce_panne`: the notice of an Odea outage.
func AnnounceOutage(kind, detail string, duration float64) string {
	unit := fmt.Sprintf("%d s", int64(duration))
	if duration >= 120 {
		unit = fmt.Sprintf("%d min", int64(duration/60))
	}
	return "Odea unreachable for " + unit + " (" + kind + "): " + detail + " — no message lost " +
		"(cursors kept by Odea), I retry with a growing delay."
}
