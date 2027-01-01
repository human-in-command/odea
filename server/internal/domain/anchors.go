package domain

import (
	"encoding/json"
	"html"
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

const (
	AnchorStateIntact   = "intact"
	AnchorStateFound    = "found"
	AnchorStateModified = "modified"

	AnchorCut = " […] "
)

var (
	anchorLinkRe    = regexp.MustCompile(`!?\[([^\]]*)\]\([^)]*\)`)
	anchorLinkRefRe = regexp.MustCompile(`!?\[([^\]]*)\]\[[^\]]*\]`)
	anchorTagRe     = regexp.MustCompile(`</?[A-Za-z][^>:\n]*>`)
	anchorBulletRe  = regexp.MustCompile(`(?m)^[ \t]*(?:[-+*]|\d+[.)])[ \t]+`)
	anchorRuleRe    = regexp.MustCompile(`(?m)^[ \t|]*[-=:|]{3,}[ \t|:=-]*$`)
	anchorMarksRe   = regexp.MustCompile("[" + `\s*_` + "`" + `~#<>|\\` + "]+")
)

func CanonicalizeAnchorText(text string) string {
	t := norm.NFC.String(text)
	t = anchorLinkRe.ReplaceAllString(t, "$1")
	t = anchorLinkRefRe.ReplaceAllString(t, "$1")
	t = anchorTagRe.ReplaceAllString(t, "")
	t = anchorBulletRe.ReplaceAllString(t, "")
	t = anchorRuleRe.ReplaceAllString(t, "")
	t = html.UnescapeString(t)
	return anchorMarksRe.ReplaceAllString(t, "")
}

func AnchorState(anchorVersion *int, blockVersion int, quote string, blockContent string) string {
	if anchorVersion == nil || strings.TrimSpace(quote) == "" {
		return ""
	}
	if blockVersion <= 0 || blockVersion == *anchorVersion {
		return AnchorStateIntact
	}
	text := CanonicalizeAnchorText(blockContent)
	if strings.Contains(quote, AnchorCut) {
		start, end, _ := strings.Cut(quote, AnchorCut)
		a, b := CanonicalizeAnchorText(start), CanonicalizeAnchorText(end)
		if a != "" && b != "" {
			if idx := strings.Index(text, a); idx >= 0 && strings.Index(text[idx+len(a):], b) >= 0 {
				return AnchorStateFound
			}
		}
		return AnchorStateModified
	}
	needle := CanonicalizeAnchorText(quote)
	if needle != "" && strings.Contains(text, needle) {
		return AnchorStateFound
	}
	return AnchorStateModified
}

func ExtractAnchorQuote(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var obj struct {
		Quote    string `json:"quote"`
		Citation string `json:"citation"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return ""
	}
	if strings.TrimSpace(obj.Quote) != "" {
		return obj.Quote
	}
	if strings.TrimSpace(obj.Citation) != "" {
		return obj.Citation
	}
	return ""
}
