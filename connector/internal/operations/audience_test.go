package operations

import (
	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
	"strings"
	"testing"

	"odea/connector/internal/grammar"
	"odea/connector/internal/pyjson"
)

// For whom a document or a review deck is. `--note` sends `destinataire:
// agents`, `--pour-humain` `humain`; without either, the body says nothing
// (the server deduces); the output says the choice and its reason.

func repo(audience, reason, human string) any {
	r := v3fake.JSON(v3fake.Document(498, 1, "Brief", apiv3.DocumentAudience(audience)))
	r.Set("display", "inline")
	r.Set("audience_reason", reason)
	if human != "" {
		r.Set("audience_human", human)
	}
	return v3fake.Unserved(r, "display", "audience_reason", "audience_human")
}

func sentBody(t *testing.T, seenSet *[]recordedCall) *pyjson.Object {
	t.Helper()
	if len(*seenSet) != 1 {
		t.Fatalf("appels : %+v", *seenSet)
	}
	c, ok := (*seenSet)[0].body.(*pyjson.Object)
	if !ok {
		t.Fatalf("corps : %#v", (*seenSet)[0].body)
	}
	return c
}

func TestDepositAskedAudience(t *testing.T) {
	text := "le brief"
	for _, c := range []struct {
		flag, expected string
	}{{"note", "agents"}, {"for_human", "human"}} {
		g, seenSet := responses(repo(c.expected, "requested", "Emma"))
		output, err := g.deposit(A{"thread": grammar.Int64(88), "title": grammar.Str("Brief"), c.flag: grammar.Bool(true)}, &text)
		if err != nil {
			t.Fatal(err)
		}
		if d := sentBody(t, seenSet).Get("audience"); d != c.expected {
			t.Errorf("--%s : destinataire %v", c.flag, d)
		}
		if !strings.Contains(output.Text, "as requested") {
			t.Errorf("--%s : sortie %q", c.flag, output.Text)
		}
	}
}

func TestDepositWithoutAudienceLetsServerInfer(t *testing.T) {
	text := "le brief"
	g, seenSet := responses(repo("human", "human_in_thread", "Emma"))
	output, err := g.deposit(A{"thread": grammar.Int64(88), "title": grammar.Str("Brief")}, &text)
	if err != nil {
		t.Fatal(err)
	}
	if sentBody(t, seenSet).Get("audience") != nil {
		t.Error("le corps ne devrait rien dire")
	}
	expected := "ok document #498 \"Brief\" · thread 88 · for Emma (they are in the thread; for an agent note: --note)"
	if output.Text != expected {
		t.Errorf("sortie : %q", output.Text)
	}
}

func TestDepositWithoutHumanIsNote(t *testing.T) {
	text := "le brief"
	g, _ := responses(repo("agents", "no_human", ""))
	output, err := g.deposit(A{"thread": grammar.Int64(88), "title": grammar.Str("Brief")}, &text)
	if err != nil {
		t.Fatal(err)
	}
	expected := "ok document #498 \"Brief\" · thread 88 · note (no human in the thread; for the human: --for-human)"
	if output.Text != expected {
		t.Errorf("sortie : %q", output.Text)
	}
}

func TestDepositNoteAndForHumanConflict(t *testing.T) {
	text := "le brief"
	g, seenSet := responses()
	_, err := g.deposit(A{"thread": grammar.Int64(88), "title": grammar.Str("Brief"), "note": grammar.Bool(true), "for_human": grammar.Bool(true)}, &text)
	if err == nil || !strings.Contains(err.Error(), "contradict") {
		t.Fatalf("erreur : %v", err)
	}
	if len(*seenSet) != 0 {
		t.Errorf("rien ne devait partir : %+v", *seenSet)
	}
}

func TestDeckOpenAudience(t *testing.T) {
	g, seenSet := responses(v3fake.Unserved(pyjson.O("id", int64(8), "title", "Plan", "nature", "read",
		"audience", "agents", "audience_reason", "requested"), "audience_reason"))
	output, err := g.work(A{"operation": grammar.Str("open"), "thread": grammar.Int64(88), "title": grammar.Str("Plan"),
		"note": grammar.Bool(true)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if d := sentBody(t, seenSet).Get("audience"); d != "agents" {
		t.Errorf("destinataire %v", d)
	}
	if output.Text != "ok deck #8 \"Plan\" · thread 88 · note (as requested)" {
		t.Errorf("sortie : %q", output.Text)
	}
}

func TestDeckToDecideIsForHuman(t *testing.T) {
	g, _ := responses(v3fake.Unserved(pyjson.O("id", int64(9), "title", "Choix", "nature", "decide",
		"audience", "human", "audience_reason", "to_decide"), "audience_reason"))
	output, err := g.work(A{"operation": grammar.Str("open"), "thread": grammar.Int64(88), "title": grammar.Str("Choix")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(output.Text, " · for the human (a review deck to decide is always for them)") {
		t.Errorf("sortie : %q", output.Text)
	}
}

func documentList() *pyjson.Object {
	doc := func(id int64, title string, dest apiv3.DocumentAudience) apiv3.DocumentListItemResponse {
		human, machine := "Emma", "host"
		return apiv3.DocumentListItemResponse{DocumentResponse: apiv3.DocumentResponse{ID: id, Title: title,
			Audience: dest, CreatedAt: "2026-10-30T10:00:00Z", Author: apiv3.ActorIdentity{Name: "nexus", Machine: &machine}},
			AudienceHuman: &human}
	}
	return v3fake.JSON(apiv3.DocumentListResponse{Items: []apiv3.DocumentListItemResponse{
		doc(1, "Étude", apiv3.DocumentAudienceHuman), doc(2, "Brief", apiv3.DocumentAudienceAgents)}})
}

func TestDocumentsMarkAndFilter(t *testing.T) {
	g, _ := responses(documentList())
	output, err := g.documents(A{"thread": grammar.Int64(88)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(output.Text, "\n")
	if len(lines) != 2 || !strings.HasSuffix(lines[0], " · for Emma") || !strings.HasSuffix(lines[1], " · note") {
		t.Errorf("sortie : %q", output.Text)
	}
	for flag, rest := range map[string]string{"notes": "Brief", "for_human": "Étude"} {
		g, _ := responses(documentList())
		output, err := g.documents(A{"thread": grammar.Int64(88), flag: grammar.Bool(true)}, nil)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Count(output.Text, "\n") != 0 || !strings.Contains(output.Text, rest) {
			t.Errorf("--%s : %q", flag, output.Text)
		}
	}
	g, _ = responses()
	if _, err := g.documents(A{"thread": grammar.Int64(88), "notes": grammar.Bool(true), "for_human": grammar.Bool(true)}, nil); err == nil {
		t.Error("--notes et --pour-humain ensemble acceptés")
	}
}

func TestGrammarKnowsFlags(t *testing.T) {
	g, err := grammar.Embedded()
	if err != nil {
		t.Fatal(err)
	}
	for command, names := range map[string][]string{
		"deposer":    {"note", "for_human"},
		"assemblage": {"note", "for_human"},
		"travail":    {"note", "for_human"},
		"documents":  {"notes", "for_human"},
	} {
		help, err := g.Help(command)
		if err != nil {
			t.Fatal(err)
		}
		for _, n := range names {
			var flag string
			for _, o := range g.Command(command).Opts {
				if o.Name == n {
					flag = o.Flags[len(o.Flags)-1]
				}
			}
			if flag == "" || !strings.Contains(help, flag) {
				t.Errorf("the help of %s does not show the option %s", command, n)
			}
		}
	}
	r, err := g.Parse([]string{"deposer", "88", "--titre", "Brief", "--note"})
	if err != nil || !r.Args.Bool("note") || r.Args.Bool("for_human") {
		t.Fatalf("deposer --note : %+v / %v", r, err)
	}
	r, err = g.Parse([]string{"documents", "88", "--notes"})
	if err != nil || !r.Args.Bool("notes") {
		t.Fatalf("documents --notes : %+v / %v", r, err)
	}
}
