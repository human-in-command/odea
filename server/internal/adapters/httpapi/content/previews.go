package content

import (
	"context"
	"regexp"
	"strings"

	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

const (
	// DeckPreviewMaxImages caps preview attachment IDs returned for a deck row.
	DeckPreviewMaxImages = 6
	// DeckPreviewMaxRunes caps the plain-text excerpt length for a deck preview.
	DeckPreviewMaxRunes = 160
)

// DeckPreview summarizes preview image IDs and text excerpt for a deck list row.
type DeckPreview = httpx.DeckPreview

// AttachmentDeckInfo identifies the enclosing deck of an attachment for list views.
type AttachmentDeckInfo struct {
	DeckID        int64
	DocumentTitle string
}

var (
	deckMDLinkPattern             = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	deckMDTableSepPattern         = regexp.MustCompile(`^(?:\|?\s*:?-{3,}:?\s*(?:\|\s*:?-{3,}:?\s*)+\|?|\|\s*:?-{3,}:?\s*\|)$`)
	deckMDHRulePattern            = regexp.MustCompile(`^(?:[-*_]\s*){3,}$`)
	deckMDItalicUnderscorePattern = regexp.MustCompile(`(^|[\s(\[{"'.,;:!?])_([^_\n]+?)_([\s)\]}"'.,;:!?]|$)`)
)

func stripLeadingMarkdownHeader(line string) string {
	s := strings.TrimSpace(line)
	if !strings.HasPrefix(s, "#") {
		return s
	}
	trimmed := strings.TrimLeft(s, "#")
	if trimmed == "" || trimmed[0] == ' ' || trimmed[0] == '\t' {
		return strings.TrimSpace(trimmed)
	}
	return s
}

func stripInlineMarkdown(text string) string {
	s := deckMDLinkPattern.ReplaceAllString(text, "$1")
	s = strings.NewReplacer("`", "", "~~", "", "*", "", "__", "").Replace(s)
	s = deckMDItalicUnderscorePattern.ReplaceAllString(s, "$1$2$3")
	s = deckMDItalicUnderscorePattern.ReplaceAllString(s, "$1$2$3")
	return strings.Join(strings.Fields(s), " ")
}

func cleanDeckExcerptTableLine(s string) string {
	rawCells := strings.Split(s, "|")
	cells := make([]string, 0, len(rawCells))
	for _, cell := range rawCells {
		if c := stripInlineMarkdown(cell); c != "" {
			cells = append(cells, c)
		}
	}
	return strings.Join(cells, " · ")
}

func cleanDeckExcerptLine(line string) string {
	s := strings.TrimSpace(line)
	if s == "" {
		return ""
	}
	if deckMDHRulePattern.MatchString(s) || deckMDTableSepPattern.MatchString(s) {
		return ""
	}
	for strings.HasPrefix(s, ">") {
		s = strings.TrimLeft(s[1:], " \t")
	}
	s = stripLeadingMarkdownHeader(s)
	if s == "" {
		return ""
	}
	if strings.HasPrefix(s, "|") || strings.Contains(s, " | ") || (strings.Contains(s, "|") && strings.HasSuffix(s, "|")) {
		return cleanDeckExcerptTableLine(s)
	}
	return stripInlineMarkdown(s)
}

func isDeckExcerptHeading(line string) bool {
	s := strings.TrimSpace(line)
	return stripLeadingMarkdownHeader(s) != s
}

func endsDeckExcerptSentence(s string) bool {
	return strings.ContainsRune(".?!:;…", []rune(s)[len([]rune(s))-1])
}

func openingFence(line string) string {
	s := strings.TrimLeft(line, "> \t")
	rest := strings.TrimLeft(s, "`")
	if len(s)-len(rest) >= 3 && !strings.Contains(rest, "`") {
		return s[:len(s)-len(rest)]
	}
	if rest = strings.TrimLeft(s, "~"); len(s)-len(rest) >= 3 {
		return s[:len(s)-len(rest)]
	}
	return ""
}

func closesFence(line, fence string) bool {
	s := strings.TrimRight(strings.TrimLeft(line, "> \t"), " \t")
	return strings.HasPrefix(s, fence) && strings.Trim(s, fence[:1]) == ""
}

func linesOutsideCode(lines []string) []string {
	kept := make([]string, 0, len(lines))
	fence := ""
	for _, line := range lines {
		switch {
		case fence != "":
			if closesFence(line, fence) {
				fence = ""
			}
		case openingFence(line) != "":
			fence = openingFence(line)
		default:
			kept = append(kept, line)
		}
	}
	return kept
}

// BuildDeckExcerpt extracts a bounded plain-text summary from Markdown content.
func BuildDeckExcerpt(content string) string {
	normalized := strings.ReplaceAll(strings.ReplaceAll(content, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(normalized, "\n")
	parts := make([]string, 0, len(lines))
	afterHeading := false
	for _, line := range linesOutsideCode(lines) {
		cleaned := cleanDeckExcerptLine(line)
		if cleaned == "" {
			continue
		}
		if afterHeading && !endsDeckExcerptSentence(parts[len(parts)-1]) {
			parts[len(parts)-1] += " ·"
		}
		parts = append(parts, cleaned)
		afterHeading = isDeckExcerptHeading(line)
	}
	if len(parts) == 0 {
		return ""
	}
	joined := strings.Join(strings.Fields(strings.Join(parts, " ")), " ")
	runes := []rune(joined)
	if len(runes) > DeckPreviewMaxRunes {
		truncated := strings.TrimRight(string(runes[:DeckPreviewMaxRunes-1]), " \t\n\r")
		return truncated + "…"
	}
	return joined
}

func appendUniquePreviewImageID(p *DeckPreview, attID int64) {
	if len(p.PreviewAttachmentIDs) >= DeckPreviewMaxImages {
		return
	}
	for _, existing := range p.PreviewAttachmentIDs {
		if existing == attID {
			return
		}
	}
	p.PreviewAttachmentIDs = append(p.PreviewAttachmentIDs, attID)
	p.HasImages = len(p.PreviewAttachmentIDs) > 0
}

func applyDeckPreviewBlock(p *DeckPreview, blk contentports.DeckPreviewBlockRow) {
	if blk.AttachmentID != nil && *blk.AttachmentID > 0 {
		p.HasFiles = true
		ct := ResolveAttachmentContentType(blk.AttachmentName, blk.AttachmentContentType, nil)
		if strings.HasPrefix(ct, "image/") {
			appendUniquePreviewImageID(p, *blk.AttachmentID)
		}
	}
	if blk.BlockType == "text" && strings.TrimSpace(blk.Content) != "" {
		p.HasText = true
		if p.Excerpt == "" {
			p.Excerpt = BuildDeckExcerpt(blk.Content)
		}
	}
}

// LoadDeckToReviewCounts returns the pending decision count per deck.
func LoadDeckToReviewCounts(ctx context.Context, svc *contentapp.Service, deckIDs []int64) (map[int64]int, error) {
	if svc == nil || len(deckIDs) == 0 {
		return make(map[int64]int), nil
	}
	return svc.ListDeckToReviewCounts(ctx, deckIDs)
}

func DeckPreviewOf(blocks []domain.Block) DeckPreview {
	p := DeckPreview{PreviewAttachmentIDs: make([]int64, 0)}
	for _, b := range blocks {
		row := contentports.DeckPreviewBlockRow{BlockType: b.Type, AttachmentID: b.AttachmentID}
		if b.Content != nil {
			row.Content = *b.Content
		}
		if b.Attachment != nil {
			row.AttachmentName, row.AttachmentContentType = b.Attachment.Name, b.Attachment.ContentType
		}
		applyDeckPreviewBlock(&p, row)
	}
	return p
}

// LoadDeckPreviewsBulk builds preview metadata for the requested deck IDs.
func LoadDeckPreviewsBulk(ctx context.Context, svc *contentapp.Service, deckIDs []int64) (map[int64]DeckPreview, error) {
	out := make(map[int64]DeckPreview, len(deckIDs))
	if svc == nil || len(deckIDs) == 0 {
		return out, nil
	}
	blocks, err := svc.ListDeckPreviewBlocks(ctx, deckIDs)
	if err != nil {
		return nil, err
	}
	for _, blk := range blocks {
		p, exists := out[blk.DeckID]
		if !exists {
			p = DeckPreview{PreviewAttachmentIDs: make([]int64, 0)}
		}
		applyDeckPreviewBlock(&p, blk)
		out[blk.DeckID] = p
	}
	return out, nil
}

// LoadAttachmentDecksBulk maps attachment IDs to their enclosing deck metadata.
func LoadAttachmentDecksBulk(ctx context.Context, svc *contentapp.Service, attachmentIDs []int64) (map[int64]AttachmentDeckInfo, error) {
	out := make(map[int64]AttachmentDeckInfo, len(attachmentIDs))
	if svc == nil || len(attachmentIDs) == 0 {
		return out, nil
	}
	raw, err := svc.ListAttachmentParentDecks(ctx, attachmentIDs)
	if err != nil {
		return nil, err
	}
	for attID, info := range raw {
		out[attID] = AttachmentDeckInfo{
			DeckID:        info.DeckID,
			DocumentTitle: info.DocumentTitle,
		}
	}
	return out, nil
}
