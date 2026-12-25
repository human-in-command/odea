package domain

import (
	"slices"
	"strings"
)

type DeckVersionView struct {
	Since   int
	Hidden  []int64
	Removed []RemovedPanel
}

type RemovedPanel struct {
	ID      int64
	Excerpt string
}

type DeckVersionViewInput struct {
	Shown, Base   []Block
	HumanAgentIDs []int64
	Sends         []DeckSend
	PendingParts  []int64
	RepliedParts  []int64
	Version       int
}

func LastSentVersion(sends []DeckSend, version int) int {
	last := 0
	for _, s := range sends {
		if s.Round < version {
			last = max(last, s.Round)
		}
	}
	return last
}

func NewDeckVersionView(in DeckVersionViewInput) *DeckVersionView {
	since := LastSentVersion(in.Sends, in.Version)
	recorded := slices.ContainsFunc(in.Base, func(b Block) bool { return b.RecordedAt != 0 })
	if since == 0 || !recorded {
		return nil
	}
	earlier := slices.DeleteFunc(slices.Clone(in.Sends), func(s DeckSend) bool { return s.Round >= in.Version })
	base := make(map[int64]Block, len(in.Base))
	for _, b := range in.Base {
		base[b.ID] = b
	}
	kept := make(map[int64]bool, len(in.Shown))
	live := make(map[int64]bool, len(in.Shown))
	for _, b := range in.Shown {
		if b.ArchivedAt != nil {
			continue
		}
		panel := panelOf(b)
		live[b.ID] = true
		then, known := base[b.ID]
		unsent := func(c Block) bool {
			return IsBlockDecided(c.Status) && slices.Contains(in.HumanAgentIDs, c.UpdatedBy) &&
				DeckAnswerUnsent(since, c.UpdatedAt, earlier)
		}
		if !known || changedSince(then, b) || unsent(b) || unsent(then) || slices.Contains(in.RepliedParts, b.ID) || slices.Contains(in.PendingParts, b.ID) {
			kept[panel] = true
		}
	}
	view := &DeckVersionView{Since: since, Hidden: []int64{}, Removed: []RemovedPanel{}}
	for _, b := range in.Base {
		if live[b.ID] {
			continue
		}
		if b.PanelID == nil {
			view.Removed = append(view.Removed, RemovedPanel{ID: b.ID, Excerpt: blockExcerpt(b)})
		} else {
			kept[*b.PanelID] = true
		}
	}
	for _, b := range in.Shown {
		if b.SectionID != nil && kept[panelOf(b)] {
			kept[*b.SectionID] = true
		}
	}
	for _, b := range in.Shown {
		if live[b.ID] && !kept[panelOf(b)] {
			view.Hidden = append(view.Hidden, b.ID)
		}
	}
	return view
}

func panelOf(b Block) int64 {
	if b.PanelID != nil {
		return *b.PanelID
	}
	return b.ID
}

func changedSince(then, now Block) bool {
	edited := then.FirstEdit != 0 && (now.RecordedAt == 0 || then.FirstEdit <= now.RecordedAt)
	return edited || text(then.Content) != text(now.Content) || text(then.Caption) != text(now.Caption) ||
		attachmentOf(then) != attachmentOf(now)
}

func text(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func attachmentOf(b Block) int64 {
	if b.AttachmentID == nil {
		return 0
	}
	return *b.AttachmentID
}

func blockExcerpt(b Block) string {
	line := text(b.Content)
	if strings.TrimSpace(line) == "" {
		line = text(b.Caption)
	}
	if strings.TrimSpace(line) == "" && b.Attachment != nil {
		line = b.Attachment.Name
	}
	line, _, _ = strings.Cut(strings.TrimSpace(line), "\n")
	runes := []rune(strings.TrimLeft(line, "# "))
	if len(runes) > 60 {
		return string(runes[:59]) + "…"
	}
	return string(runes)
}

func VisibleBlocks(blocks []Block, view *DeckVersionView) []Block {
	if view == nil {
		return blocks
	}
	return slices.DeleteFunc(slices.Clone(blocks), func(b Block) bool { return slices.Contains(view.Hidden, b.ID) })
}

func PendingParts(blocks []Block, sends []DeckSend, version int) []int64 {
	return partsRemarked(blocks, func(r BlockRemark) bool {
		return IsHumanAgentType(r.Author.AgentType) && r.Round <= version && DeckAnswerUnsent(r.Round, r.At, sends)
	})
}

func RepliedParts(blocks []Block, sends []DeckSend, version int) []int64 {
	last := LastSendAt(slices.DeleteFunc(slices.Clone(sends), func(s DeckSend) bool { return s.Round >= version }))
	if last == nil {
		return nil
	}
	return partsRemarked(blocks, func(r BlockRemark) bool {
		return !IsHumanAgentType(r.Author.AgentType) && r.At.After(*last)
	})
}

func partsRemarked(blocks []Block, matches func(BlockRemark) bool) []int64 {
	var parts []int64
	for _, b := range blocks {
		if slices.ContainsFunc(b.Remarks, matches) {
			parts = append(parts, b.ID)
		}
	}
	return parts
}
