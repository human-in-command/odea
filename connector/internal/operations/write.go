// The writing operations on a thread: post, write, hide, react.
package operations

import (
	"encoding/json"
	"fmt"
	"net/url"
	"path/filepath"

	"odea/shared/apiv3"
)

// -- write --

type postedMessageDetail struct {
	ID      jsonID                  `json:"id"`
	Request jsonObj[requestMetaObj] `json:"request"`
}

type postMessageResponse struct {
	Message             jsonObj[postedMessageDetail] `json:"message"`
	Reminders           jsonObjList[reminderItem]    `json:"reminders"`
	PendingDeliveryNote jsonStr                      `json:"pending_delivery_note"`
	UnwokenNote         jsonStr                      `json:"unwoken_note"`
}

type writeRequest struct {
	Content *string           `json:"content"`
	Files   []json.RawMessage `json:"files,omitempty"`
	Summary *string           `json:"summary,omitempty"`
	ReplyTo *int64            `json:"reply_to,omitempty"`
}

type hideResponse struct {
	Already jsonBool `json:"already"`
}

type reactResponse struct {
	Emoji    jsonStr  `json:"emoji"`
	Label    jsonStr  `json:"label"`
	Change   jsonBool `json:"change"`
	Notified jsonBool `json:"notified"`
}

func (g *Operations) post(thread string, body any, secretOK bool) (postMessageResponse, any, error) {
	var p any
	if secretOK {
		p = "true"
	}
	rawResp, err := g.callTyped("POST", "/api/v3/threads/"+thread+"/messages"+Q(Param{"allow_secret_like", p}), body)
	if err != nil {
		return postMessageResponse{}, nil, err
	}
	return decodeReply[postMessageResponse](rawResp)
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
			data, err := ReadFile(path, MaxAttachment)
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
			if err := decodeContentValue(ur, &uo); err != nil {
				return Output{}, err
			}
			attID := uo.Attachment.ID
			if attID == 0 {
				attID = decodeFieldFromRaw[int64](ur, "id")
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
	head := "ok #" + r.Message.Val.ID.String()
	if len(fileIDs) == 1 {
		head += " · 1 file"
	} else if len(fileIDs) > 1 {
		head += fmt.Sprintf(" · %d files", len(fileIDs))
	}
	head += " · thread " + thread
	lines := append([]string{head}, formatReminders(r.Reminders)...)
	if r.PendingDeliveryNote.Val != "" {
		lines = append(lines, OneLine(r.PendingDeliveryNote.Val, 300))
	}
	if r.UnwokenNote.Val != "" {
		lines = append(lines, OneLine(r.UnwokenNote.Val, 400))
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
	r, raw, err := decodeReply[hideResponse](rawResp)
	if err != nil {
		return Output{}, err
	}
	already := ""
	if r.Already.Val {
		already = " (already done)"
	}
	return Output{Text: "ok #" + a.String("message") + " " + done + already + " · thread " + a.String("thread"), Raw: raw}, nil
}

// react: the session's reaction on a message, PUT to set it, DELETE to
// remove it (`--remove`). The reaction (the emoji or its label) passes as
// is, encoded in the path: only the server knows the palette and reads the
// label.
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
	r, raw, err := decodeReply[reactResponse](rawResp)
	if err != nil {
		return Output{}, err
	}
	head := "ok #" + a.String("message") + " " + r.Emoji.Val
	change := r.Change.Val
	var text string
	if a.Bool("remove") {
		text = head + " removed"
		if !change {
			text += " (not set)"
		}
		text += " · thread " + a.String("thread")
	} else {
		text = head + " " + r.Label.Val
		if !change {
			text += " (already set)"
		}
		text += " · thread " + a.String("thread")
		if r.Notified.Val {
			text += " · author notified"
		}
	}
	return Output{Text: text, Raw: raw}, nil
}
