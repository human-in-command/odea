package operations

import (
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
)

// odea deposer --remplace <d> — a new version of the document, which keeps
// its number. The body goes to POST …/documents/<d>/version; the output says
// the number, the version and who will see it as modified; nothing sent if
// the command contradicts itself.

func version(n int64, audience, human string, unchanged bool) any {
	r := v3fake.JSON(apiv3.DocumentReplaceResponse{
		DocumentResponse: v3fake.Document(396, n, "Plan", apiv3.DocumentAudience(audience)), Unchanged: unchanged})
	if human != "" {
		r.Set("audience_human", human)
	}
	return v3fake.Unserved(r, "audience_human")
}

func TestReplaceSendsVersion(t *testing.T) {
	text := "le texte à jour"
	g, seenSet := responses(version(3, "human", "Emma", false))
	output, err := g.deposit(A{"thread": grammar.Int64(98), "replaces": grammar.Int64(396)}, &text)
	if err != nil {
		t.Fatal(err)
	}
	if v := (*seenSet)[0]; v.method != "POST" || v.path != "/api/v3/threads/98/documents/396/version" {
		t.Errorf("appel : %+v", v)
	}
	c := sentBody(t, seenSet)
	if c.Get("content") != "le texte à jour" || c.Get("title") != nil {
		t.Errorf("corps : %+v", c)
	}
	if output.Text != "ok document #396 v3 · thread 98 (Emma will see it modified)" {
		t.Errorf("sortie : %q", output.Text)
	}
}

func TestReplaceChangesTitle(t *testing.T) {
	text := "x"
	g, seenSet := responses(version(2, "human", "Emma", false))
	if _, err := g.deposit(A{"thread": grammar.Int64(98), "replaces": grammar.Int64(396), "title": grammar.Str("Plan v2")}, &text); err != nil {
		t.Fatal(err)
	}
	if c := sentBody(t, seenSet); c.Get("title") != "Plan v2" {
		t.Errorf("corps : %+v", c)
	}
}

func TestReplaceNoteAndUnchanged(t *testing.T) {
	text := "x"
	g, _ := responses(version(2, "agents", "", false))
	output, err := g.deposit(A{"thread": grammar.Int64(98), "replaces": grammar.Int64(396)}, &text)
	if err != nil || output.Text != "ok document #396 v2 · thread 98 (agent note)" {
		t.Errorf("note : %q / %v", output.Text, err)
	}
	g, _ = responses(version(1, "human", "Emma", true))
	output, err = g.deposit(A{"thread": grammar.Int64(98), "replaces": grammar.Int64(396)}, &text)
	if err != nil || !strings.Contains(output.Text, "v1 · thread 98 · unchanged") || strings.Contains(output.Text, "modified") {
		t.Errorf("inchangé : %q / %v", output.Text, err)
	}
}

func TestReplaceRefusesContradictions(t *testing.T) {
	text := "x"
	for _, a := range []A{
		{"thread": grammar.Int64(98), "replaces": grammar.Int64(396), "note": grammar.Bool(true)},
		{"thread": grammar.Int64(98), "replaces": grammar.Int64(396), "for_human": grammar.Bool(true)},
		{"thread": grammar.Int64(98), "replaces": grammar.Int64(396), "display": grammar.Str("large")},
	} {
		g, seenSet := responses()
		if _, err := g.deposit(a, &text); err == nil {
			t.Errorf("%v accepté", a)
		}
		if len(*seenSet) != 0 {
			t.Errorf("%v : appel parti", a)
		}
	}
}

func TestDepositWithoutTitleNorReplaceRefused(t *testing.T) {
	text := "x"
	g, seenSet := responses()
	if _, err := g.deposit(A{"thread": grammar.Int64(98)}, &text); err == nil {
		t.Error("dépôt sans titre accepté")
	}
	if len(*seenSet) != 0 {
		t.Error("appel parti sans titre")
	}
}

func TestVersionShownInLists(t *testing.T) {
	doc := func(id int64, v int) apiv3.DocumentListItemResponse {
		human, machine := "Emma", "host"
		return apiv3.DocumentListItemResponse{DocumentResponse: apiv3.DocumentResponse{ID: id, Title: "Plan", Version: v,
			CreatedAt: "2026-10-30T10:00:00Z", Author: apiv3.ActorIdentity{Name: "nexus", Machine: &machine},
			Audience: apiv3.DocumentAudienceHuman}, AudienceHuman: &human}
	}
	g, _ := responses(v3fake.JSON(apiv3.DocumentListResponse{Items: []apiv3.DocumentListItemResponse{doc(1, 1), doc(2, 3)}}))
	output, err := g.documents(A{"thread": grammar.Int64(98)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	l := strings.Split(output.Text, "\n")
	if len(l) != 2 || strings.Contains(l[0], " v1") || !strings.Contains(l[1], " · v3") {
		t.Errorf("liste : %q", output.Text)
	}
	machine, body := "host", "body"
	g, _ = responses(v3fake.JSON(apiv3.DocumentResponse{ID: 2, Title: "Plan", Version: 3, Content: &body,
		CreatedAt: "2026-10-30T10:00:00Z", Author: apiv3.ActorIdentity{Name: "nexus", Machine: &machine}}))
	output, err = g.document(A{"thread": grammar.Int64(98), "d": grammar.Int64(2)}, nil)
	if err != nil || !strings.Contains(output.Text, "(document #2 · v3 · ") {
		t.Errorf("document : %q / %v", output.Text, err)
	}
}

func TestGrammarKnowsReplace(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	r, err := g.Parse([]string{"deposer", "98", "--remplace", "396"})
	if rep, ok := r.Args.Int64("replaces"); err != nil || !ok || rep != 396 || r.Args.Has("title") {
		t.Fatalf("deposer --remplace : %+v / %v", r, err)
	}
	r, err = g.Parse([]string{"deposer", "98", "--titre", "Brief"})
	if err != nil || r.Args.Has("replaces") {
		t.Fatalf("deposer --titre : %+v / %v", r, err)
	}
	if _, err := g.Parse([]string{"deposer", "98", "--remplace", "abc"}); err == nil {
		t.Error("--remplace non numérique accepté")
	}
}
