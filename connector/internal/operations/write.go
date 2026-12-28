// The writing operations on a thread: post, write, hide, react.
package operations

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"
	"strconv"

	"odea/shared/apiv3"
)

// -- write --

type writeRequest struct {
	Content *string           `json:"content"`
	Files   []json.RawMessage `json:"files,omitempty"`
	Summary *string           `json:"summary,omitempty"`
	ReplyTo *int64            `json:"reply_to,omitempty"`
}

func (g *Operations) post(thread string, body any, secretOK bool) (apiv3.PostMessageResponse, any, error) {
	var p any
	if secretOK {
		p = "true"
	}
	rawResp, err := g.callTyped("POST", "/api/v3/threads/"+thread+"/messages"+Q(Param{"allow_secret_like", p}), body)
	if err != nil {
		return apiv3.PostMessageResponse{}, nil, err
	}
	return decodeMessagingReply[apiv3.PostMessageResponse](rawResp)
}

func (g *Operations) write(a A, text *string) (Output, error) {
	thread := a.String("thread")
	files := extractArgStringList(a.Any("file"))

	var fileIDs []json.RawMessage
	if len(files) > 0 {
		if g.depositFile == nil {
			return Output{}, &OperationError{"DepotIndisponible"}
		}
		// Pre-read all files before uploading any so a bad path fails cleanly.
		type pendingFile struct {
			name string
			data []byte
		}
		pending := make([]pendingFile, 0, len(files))
		for _, path := range files {
			data, err := ReadFile(path, apiv3.AttachmentMaxBytes)
			if err != nil {
				return Output{}, err
			}
			pending = append(pending, pendingFile{name: filepath.Base(path), data: data})
		}
		var secret any
		if a.Bool("secret_ok") {
			secret = "true"
		}
		for _, p := range pending {
			ur, err := g.depositFile("/api/v3/threads/"+thread+"/attachments"+
				Q(Param{"name", p.name}, Param{"carrier", "false"}, Param{"allow_secret_like", secret}), p.data)
			if err != nil {
				return Output{}, err
			}
			var uo apiv3.AttachmentUploadResponse
			if err := decodeContentValue(rawBytesOf(ur), &uo); err != nil {
				return Output{}, err
			}
			attID := uo.Attachment.ID
			if attID == 0 {
				attID = decodeFieldFromRaw[int64](rawBytesOf(ur), "id")
			}
			if attID > 0 {
				if rawID, err := json.Marshal(attID); err == nil {
					fileIDs = append(fileIDs, json.RawMessage(rawID))
				}
			}
		}
	}

	body := writeRequest{
		Content: text,
		Files:   fileIDs,
	}
	if a.Bool("summary") {
		sum := a.String("summary")
		body.Summary = &sum
	}
	if a.Any("reply_to") != nil {
		body.ReplyTo = strictArgInt64Ptr(a.Any("reply_to"))
	}
	r, raw, err := g.post(thread, body, a.Bool("secret_ok"))
	if err != nil {
		return Output{}, err
	}
	head := "ok #" + strconv.FormatInt(r.Message.ID, 10)
	if len(fileIDs) == 1 {
		head += " · 1 file"
	} else if len(fileIDs) > 1 {
		head += fmt.Sprintf(" · %d files", len(fileIDs))
	}
	head += " · thread " + thread
	lines := append([]string{head}, formatReminders(r.Reminders)...)
	if r.PendingDeliveryNote != "" {
		lines = append(lines, OneLine(r.PendingDeliveryNote, 300))
	}
	if r.UnwokenNote != "" {
		lines = append(lines, OneLine(r.UnwokenNote, 400))
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

// hide and unhide: nothing is erased, the message keeps its place,
// hidden from reading. `supprimer`, the old name, hides.
func (g *Operations) hide(a A, _ *string) (Output, error) {
	return g.setHidden(a, "hide", "hidden")
}

func (g *Operations) unhide(a A, _ *string) (Output, error) {
	return g.setHidden(a, "unhide", "unhidden")
}

func (g *Operations) setHidden(a A, action, done string) (Output, error) {
	rawResp, err := g.call("POST", "/api/v3/threads/"+a.String("thread")+"/messages/"+a.String("message")+"/"+action, nil)
	if err != nil {
		return Output{}, err
	}
	r, raw, err := decodeMessagingReply[apiv3.MessageHiddenResponse](rawResp)
	if err != nil {
		return Output{}, err
	}
	already := ""
	if r.Already {
		already = " (already done)"
	}
	return Output{Text: "ok #" + a.String("message") + " " + done + already + " · thread " + a.String("thread"), Raw: raw}, nil
}

// react: the session's reaction on a message, PUT to set it, DELETE to
// remove it (`--remove`). The reaction (the emoji or its label) passes as
// is, encoded in the path: only the server knows the palette and reads the
// label.
// reactionMeanings is what a reaction tells its reader, for those with an
// agreed meaning; `odea help react` says the same (grammar/write.json).
var reactionMeanings = map[string]string{"👀": "I am on it", "👍": "agreed", "✅": "done", "🤔": "a doubt"}

func (g *Operations) react(a A, _ *string) (Output, error) {
	method := "PUT"
	if a.Bool("remove") {
		method = "DELETE"
	}
	path := "/api/v3/threads/" + a.String("thread") + "/messages/" + a.String("message") + "/reactions/" + url.PathEscape(a.String("reaction"))
	rawResp, err := g.call(method, path, nil)
	if err != nil {
		return Output{}, err
	}
	r, raw, err := decodeMessagingReply[apiv3.ReactionResult](rawResp)
	if err != nil {
		return Output{}, err
	}
	head := "ok #" + a.String("message") + " " + r.Emoji
	change := r.Change
	var text string
	if a.Bool("remove") {
		text = head + " removed"
		if !change {
			text += " (not set)"
		}
		text += " · thread " + a.String("thread")
	} else {
		text = head + " " + r.Label
		if !change {
			text += " (already set)"
		}
		text += " · thread " + a.String("thread")
		if r.Notified {
			text += " · author notified"
		}
		if meaning := reactionMeanings[r.Emoji]; meaning != "" && change {
			text += " · says: " + meaning
		}
	}
	return Output{Text: text, Raw: raw}, nil
}
