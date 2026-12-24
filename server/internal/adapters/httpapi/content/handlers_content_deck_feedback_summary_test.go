package content

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"odea/server/internal/domain"
)

type feedbackSummaryCase struct {
	deck    domain.Deck
	blocks  []domain.Block
	remarks []domain.BlockRemark
}

func feedbackSummaryCases() map[string]feedbackSummaryCase {
	choices := []domain.DeckChoice{{Key: "yes", Label: "Oui"}, {Key: "no", Label: "Non"}, {Key: "later", Label: "Plus tard"}}
	status := func(s string) *string { return &s }
	text := func(id int64, content string, st string) domain.Block {
		c := content
		b := domain.Block{ID: id, Type: "text", Content: &c, Choices: choices}
		if st != "" {
			b.Status = status(st)
		}
		return b
	}
	archived := text(99, "Archived", "yes")
	at := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	archived.ArchivedAt = &at
	manyBlocks := []domain.Block{}
	for i := int64(1); i <= 11; i++ {
		manyBlocks = append(manyBlocks, text(i, fmt.Sprintf("# Point %d\nbody", i), "yes"))
	}
	manyBlocks = append(manyBlocks, text(20, "Autre", "custom"), text(21, "En attente", "to_review"), text(22, "Ancien statut", "a_voir"))
	blockRef := func(id int64) *int64 { return &id }
	manyRemarks := []domain.BlockRemark{}
	for i := int64(1); i <= 27; i++ {
		manyRemarks = append(manyRemarks, domain.BlockRemark{ID: i, Body: fmt.Sprintf("  Remarque   numéro %d\n avec  espaces ", i)})
	}
	attach := text(30, "", "no")
	attach.Content = nil
	attach.Type = "attachment"
	attach.Caption = status("Légende de la pièce")
	attach2 := text(31, "", "no")
	attach2.Content = nil
	attach2.Type = "attachment"
	attach2.Attachment = &domain.BlockAttachment{Name: "plan.pdf"}
	attach3 := text(32, "", "")
	attach3.Content = nil
	attach3.Type = "attachment"
	noContent := text(33, "", "later")
	noContent.Content = nil
	section := domain.Block{ID: 40, Type: "section", Content: status("# Partie")}
	long := text(41, strings.Repeat("très long ", 20), "yes")

	return map[string]feedbackSummaryCase{
		"empty":          {deck: domain.Deck{Nature: "decide"}},
		"read_no_remark": {deck: domain.Deck{Nature: "read"}, blocks: []domain.Block{text(1, "x", "yes")}},
		"decide_tally": {
			deck:   domain.Deck{ID: 5, ThreadID: 20, Nature: "decide"},
			blocks: []domain.Block{text(1, "# Alpha", "yes"), text(2, "Beta", "no"), text(3, "Gamma", "yes"), text(4, "Delta", "to_review"), archived, section},
		},
		"decide_many": {deck: domain.Deck{ID: 5, ThreadID: 20, Nature: "decide"}, blocks: manyBlocks},
		"decide_excerpts": {
			deck:   domain.Deck{ID: 5, ThreadID: 20, Nature: "decide"},
			blocks: []domain.Block{attach, attach2, attach3, noContent, long},
		},
		"remarks_anchored": {
			deck:   domain.Deck{ID: 5, ThreadID: 20, Nature: "read"},
			blocks: []domain.Block{text(1, "# Alpha", ""), text(2, "Beta", "")},
			remarks: []domain.BlockRemark{
				{ID: 1, Body: "Globale", BlockID: nil},
				{ID: 2, Body: "Sur alpha", BlockID: blockRef(1)},
				{ID: 3, Body: "Avec citation", BlockID: blockRef(1), Anchor: []byte(`{"quote":"Hello monde"}`)},
				{ID: 4, Body: "Avec citation alt", BlockID: blockRef(2), Anchor: []byte(`{"citation":"Bonjour"}`)},
				{ID: 5, Body: "Ancre vide", BlockID: blockRef(2), Anchor: []byte(`{"quote":"  "}`)},
				{ID: 6, Body: "Ancre invalide", BlockID: blockRef(2), Anchor: []byte(`not json`)},
				{ID: 7, Body: "Bloc inconnu", BlockID: blockRef(77), Anchor: []byte(`{"quote":"Q"}`)},
				{ID: 8, Body: "Quote non texte", BlockID: blockRef(1), Anchor: []byte(`{"quote":3,"citation":"Repli"}`)},
			},
		},
		"one_remark": {deck: domain.Deck{ID: 5, ThreadID: 20, Nature: "read"}, remarks: []domain.BlockRemark{{ID: 1, Body: "Seule"}}},
		"decide_and_remarks": {
			deck:    domain.Deck{ID: 5, ThreadID: 20, Nature: "decide"},
			blocks:  []domain.Block{text(1, "Alpha", "yes"), text(2, "Beta", "no")},
			remarks: []domain.BlockRemark{{ID: 1, Body: "Une", BlockID: blockRef(1)}, {ID: 2, Body: "Deux"}},
		},
		"many_remarks": {deck: domain.Deck{ID: 5, ThreadID: 20, Nature: "read"}, remarks: manyRemarks},
	}
}

// TestBuildFeedbackSummaries pins the short and the detailed feedback summary for
// decision tallies, remark lists and their mix. The expected strings were
// produced before buildFeedbackSummaries was split into steps. Statuses that no
// choice names are covered by TestDecisionTallySummaryUnknownStatusesSorted.
func TestBuildFeedbackSummaries(t *testing.T) {
	want := map[string][2]string{
		"decide_and_remarks": {"1 oui, 1 non · 2 remarks", "- **Decisions**: 1 oui, 1 non\n  - **Oui** (1): `#1` (Alpha)\n  - **Non** (1): `#2` (Beta)\n- **Remarks (2)**:\n  - On `#1` · Alpha (`odea block read 20 1`): Une\n  - Global: Deux"},
		"decide_excerpts":    {"1 oui, 2 non, 1 plus tard", "- **Decisions**: 1 oui, 2 non, 1 plus tard\n  - **Oui** (1): `#41` (très long très long très long très long trè…)\n  - **Non** (2): `#30` (Légende de la pièce), `#31` (plan.pdf)\n  - **Plus tard** (1): `#33` (block #33)\n- Left empty: `#32` \"block #32\". Ask again."},
		"decide_many":        {"11 oui, 1 custom", "- **Decisions**: 11 oui, 1 custom\n  - **Oui** (11): `#1` (Point 1), `#2` (Point 2), `#3` (Point 3), `#4` (Point 4), `#5` (Point 5), `#6` (Point 6), `#7` (Point 7), `#8` (Point 8) +3\n  - **custom** (1): `#20` (Autre)\n- Left empty: `#21` \"En attente\", `#22` \"Ancien statut\". Ask again."},
		"decide_tally":       {"2 oui, 1 non", "- **Decisions**: 2 oui, 1 non\n  - **Oui** (2): `#1` (Alpha), `#3` (Gamma)\n  - **Non** (1): `#2` (Beta)\n- Left empty: `#4` \"Delta\". Ask again."},
		"empty":              {"", ""},
		"many_remarks":       {"27 remarks", "- **Remarks (27)**:\n  - Global: Remarque numéro 1 avec espaces\n  - Global: Remarque numéro 2 avec espaces\n  - Global: Remarque numéro 3 avec espaces\n  - Global: Remarque numéro 4 avec espaces\n  - Global: Remarque numéro 5 avec espaces\n  - Global: Remarque numéro 6 avec espaces\n  - Global: Remarque numéro 7 avec espaces\n  - Global: Remarque numéro 8 avec espaces\n  - Global: Remarque numéro 9 avec espaces\n  - Global: Remarque numéro 10 avec espaces\n  - Global: Remarque numéro 11 avec espaces\n  - Global: Remarque numéro 12 avec espaces\n  - Global: Remarque numéro 13 avec espaces\n  - Global: Remarque numéro 14 avec espaces\n  - Global: Remarque numéro 15 avec espaces\n  - Global: Remarque numéro 16 avec espaces\n  - Global: Remarque numéro 17 avec espaces\n  - Global: Remarque numéro 18 avec espaces\n  - Global: Remarque numéro 19 avec espaces\n  - Global: Remarque numéro 20 avec espaces\n  - Global: Remarque numéro 21 avec espaces\n  - Global: Remarque numéro 22 avec espaces\n  - Global: Remarque numéro 23 avec espaces\n  - Global: Remarque numéro 24 avec espaces\n  - Global: Remarque numéro 25 avec espaces\n  - *… and 2 more remark(s) in the document.*"},
		"one_remark":         {"1 remark", "- **Remarks (1)**:\n  - Global: Seule"},
		"read_no_remark":     {"", ""},
		"remarks_anchored":   {"8 remarks", "- **Remarks (8)**:\n  - Global: Globale\n  - On `#1` · Alpha (`odea block read 20 1`): Sur alpha\n  - On `#1` · Alpha (\"*Hello monde*\") (`odea block read 20 1`): Avec citation\n  - On `#2` · Beta (\"*Bonjour*\") (`odea block read 20 2`): Avec citation alt\n  - On `#2` · Beta (`odea block read 20 2`): Ancre vide\n  - On `#2` · Beta (`odea block read 20 2`): Ancre invalide\n  - On `#77` (\"*Q*\") (`odea block read 20 77`): Bloc inconnu\n  - On `#1` · Alpha (\"*Repli*\") (`odea block read 20 1`): Quote non texte"},
	}
	for name, in := range feedbackSummaryCases() {
		short, detail := BuildFeedbackSummaries(in.deck, in.blocks, in.remarks)
		if short != want[name][0] || detail != want[name][1] {
			t.Errorf("%s: summary changed\n got: %q | %q\nwant: %q | %q", name, short, detail, want[name][0], want[name][1])
		}
	}
}

// TestDecisionTallySummaryUnknownStatusesSorted pins the order of statuses that
// no choice names: sorted by key, after the known statuses in their choice
// order. They were previously appended in map iteration order, which changed
// from one run to the next.
func TestDecisionTallySummaryUnknownStatusesSorted(t *testing.T) {
	choices := []domain.DeckChoice{{Key: "yes", Label: "Oui"}, {Key: "no", Label: "Non"}}
	status := func(s string) *string { return &s }
	text := func(id int64, st string) domain.Block {
		c := "content"
		return domain.Block{ID: id, Type: "text", Content: &c, Choices: choices, Status: status(st)}
	}
	blocks := []domain.Block{
		text(1, "yes"),
		text(2, "zeta"),
		text(3, "no"),
		text(4, "alpha"),
		text(5, "mid"),
	}
	tally, lines := decisionTallySummary(blocks)
	wantTally := "1 oui, 1 non, 1 alpha, 1 mid, 1 zeta"
	if tally != wantTally {
		t.Errorf("tally = %q, want %q", tally, wantTally)
	}
	wantLines := []string{
		"- **Decisions**: 1 oui, 1 non, 1 alpha, 1 mid, 1 zeta",
		"  - **Oui** (1): `#1` (content)",
		"  - **Non** (1): `#3` (content)",
		"  - **alpha** (1): `#4` (content)",
		"  - **mid** (1): `#5` (content)",
		"  - **zeta** (1): `#2` (content)",
	}
	if !slices.Equal(lines, wantLines) {
		t.Errorf("lines = %q, want %q", lines, wantLines)
	}
}

// A decision deck sent with panels left empty tells the author which ones, and what to
// do with each: follow its own recommendation, or ask again. A panel that has a choice
// or a remark of this round, a panel without choices and a content of a panel are not empty.
func TestFeedbackSummaryNamesThePanelsLeftEmpty(t *testing.T) {
	choices := []domain.DeckChoice{{Key: "keep", Label: "Keep"}, {Key: "drop", Label: "Drop"}}
	str := func(s string) *string { return &s }
	ref := func(v int64) *int64 { return &v }
	second := 2
	panel := func(id int64, title string, recommended *int, status *string) domain.Block {
		return domain.Block{ID: id, Type: "text", Content: str("## " + title), Choices: choices, Recommended: recommended, Status: status}
	}
	blocks := []domain.Block{
		panel(1, "Theme?", &second, str("to_review")),
		panel(2, "Font?", nil, nil),
		panel(3, "Logo?", &second, str("keep")),
		panel(4, "Icon?", &second, str("to_review")),
		{ID: 5, Type: "text", Content: str("a content of panel 4"), PanelID: ref(4)},
		{ID: 6, Type: "text", Content: str("no choices")},
	}
	remarks := []domain.BlockRemark{{ID: 1, BlockID: ref(5), Body: "Not this one"}}

	_, detail := BuildFeedbackSummaries(domain.Deck{ID: 5, ThreadID: 20, Nature: "decide"}, blocks, remarks)

	for _, want := range []string{
		"\n- Left empty: `#1` \"Theme?\" (you recommended \"Drop\"). Follow your recommendation and say so; ask again if it cannot be undone or if a remark says otherwise.\n",
		"\n- Left empty: `#2` \"Font?\". Ask again.\n",
	} {
		if !strings.Contains(detail, want) {
			t.Errorf("missing %q in:\n%s", want, detail)
		}
	}
	if n := strings.Count(detail, "Left empty"); n != 2 {
		t.Errorf("%d lines of panels left empty, want 2:\n%s", n, detail)
	}
}
