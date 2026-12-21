package content

import (
	"encoding/json"
	"testing"

	"odea/server/internal/domain"
)

func TestSrvAnyLotH2ContentWireParity(t *testing.T) {
	t.Parallel()

	assertRawParity := func(t *testing.T, name string, newVal any, oldVal any) {
		t.Helper()
		got, err := json.Marshal(newVal)
		if err != nil {
			t.Fatalf("%s: marshal new: %v", name, err)
		}
		want, err := json.Marshal(oldVal)
		if err != nil {
			t.Fatalf("%s: marshal old: %v", name, err)
		}
		if string(got) != string(want) {
			t.Fatalf("%s raw bytes mismatch:\n got: %s\nwant: %s", name, got, want)
		}
	}

	t.Run("AttachmentPreviewState and AttachmentPreviewKind preserve unknown and pointer forms", func(t *testing.T) {
		newResp := attachmentPreviewImageResponse{
			ID: 7, State: domain.AttachmentPreviewState("legacy_state"),
			Image:  attachmentPreviewSize{Width: 10, Height: 20, Animated: false},
			Kind:   domain.AttachmentPreviewKind("legacy_kind"),
			Format: "png", Width: 10, Height: 20, ContentType: "image/png", Size: 123, Name: "a.png",
		}
		oldResp := struct {
			ID          int64                 `json:"id"`
			State       string                `json:"state"`
			Image       attachmentPreviewSize `json:"image"`
			Kind        string                `json:"kind"`
			Format      string                `json:"format"`
			Width       int                   `json:"width"`
			Height      int                   `json:"height"`
			Animated    bool                  `json:"animated"`
			ContentType string                `json:"content_type"`
			Size        int64                 `json:"size"`
			Name        string                `json:"name"`
		}{
			ID: 7, State: "legacy_state",
			Image: attachmentPreviewSize{Width: 10, Height: 20, Animated: false},
			Kind:  "legacy_kind", Format: "png", Width: 10, Height: 20,
			ContentType: "image/png", Size: 123, Name: "a.png",
		}
		assertRawParity(t, "attachmentPreviewImageResponse", newResp, oldResp)

		// Pointer field FormatPt on PDF preview: nil -> null.
		pdfNull := attachmentPreviewPDF{Pages: 3, FormatPt: nil}
		oldPDFNull := struct {
			Pages    int     `json:"pages"`
			FormatPt *[2]int `json:"format_pt"`
		}{Pages: 3, FormatPt: nil}
		assertRawParity(t, "attachmentPreviewPDF null", pdfNull, oldPDFNull)
	})

	t.Run("DeckState and HumanReadState preserve unknown and empty/null/absent pointers", func(t *testing.T) {
		deck := DeckToJSON(domain.Deck{
			ID: 1, ThreadID: 2, OriginThreadID: 2, Title: "D",
			Nature: "read", Audience: "human",
			State: "legacy_deck_state", Round: 1,
		}, false)
		if deck.State != domain.DeckState("legacy_deck_state") {
			t.Fatalf("deckToJSON altered unknown state: got %q", deck.State)
		}
		reviewed := DeckToJSON(domain.Deck{
			ID: 2, ThreadID: 2, OriginThreadID: 2, Title: "D2",
			Nature: "read", Audience: "human",
			State: string(domain.DeckStateReviewed), Round: 1,
		}, false)
		if reviewed.State != domain.DeckStateReviewed {
			t.Fatalf("deckToJSON reviewed state: got %q", reviewed.State)
		}

		empty := ""
		docStateNull := documentHumanState{
			Human: nil, State: domain.HumanReadState("legacy_read"), Comment: &empty, OpenedAt: nil, FiledAt: nil,
		}
		oldDocStateNull := struct {
			Human    *string `json:"human"`
			State    string  `json:"state"`
			Comment  *string `json:"comment"`
			OpenedAt *string `json:"opened_at"`
			FiledAt  *string `json:"filed_at"`
		}{
			Human: nil, State: "legacy_read", Comment: &empty, OpenedAt: nil, FiledAt: nil,
		}
		assertRawParity(t, "documentHumanState", docStateNull, oldDocStateNull)

		// Content *string with omitempty: absent when nil, present when &"".
		docAbsent := DocumentResponse{ID: 1, SecretLike: []string{}}
		docEmpty := DocumentResponse{ID: 1, SecretLike: []string{}, Content: &empty}
		bAbs, _ := json.Marshal(docAbsent)
		bEmp, _ := json.Marshal(docEmpty)
		var mAbs, mEmp map[string]any
		_ = json.Unmarshal(bAbs, &mAbs)
		_ = json.Unmarshal(bEmp, &mEmp)
		if _, has := mAbs["content"]; has {
			t.Fatalf("expected absent content when nil, got %s", bAbs)
		}
		if v, has := mEmp["content"]; !has || v != "" {
			t.Fatalf("expected empty string content when &\"\", got %s", bEmp)
		}
	})
}
