package operations

import (
	"odea/connector/internal/grammar"
	"strings"
	"testing"
	"time"

	"odea/connector/internal/pyjson"
)

// `agora fiche --servie` — the welcome sheet as the tool received it, as is,
// then the line "served at HH:MM by <tool>: N char. / cap P".
func TestServedSheet(t *testing.T) {
	before := Now
	Now = func() time.Time { return time.Date(2026, 10, 20, 20, 0, 0, 0, time.UTC) }
	defer func() { Now = before }()
	text := "Odea — tu es z@host\n  la fiche, telle quelle\n"
	g, seenSet := fakeOperations(pyjson.O("body", text, "tool", "zcode", "source", "startup",
		"characters", 3998, "bytes", 4200, "max_characters", 24000, "max_bytes", 32768,
		"short", false, "served_at", "2026-10-20T19:31:00Z"), nil)
	g.sid = 625
	output, err := g.sheet(A{"served": grammar.Bool(true)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := text + "\nserved at 21:31 by zcode: 3998 char. / cap 24000"; output.Text != want {
		t.Errorf("sortie :\n%q\nattendu :\n%q", output.Text, want)
	}
	if len(*seenSet) != 1 || (*seenSet)[0].method != "GET" || (*seenSet)[0].path != "/api/v3/sessions/625/served-welcome" {
		t.Errorf("appels %+v", *seenSet)
	}
	// Shortened for lack of room, unknown cap.
	g, _ = fakeOperations(pyjson.O("body", "t", "tool", "cursor-ide", "characters", 1,
		"max_characters", 0, "short", true, "served_at", "2026-10-20T19:31:00Z"), nil)
	output, _ = g.sheet(A{"served": grammar.Bool(true)}, nil)
	if !strings.HasSuffix(output.Text, "1 char. / cap unknown — short sheet, for lack of room (odea welcome --full)") {
		t.Errorf("courte : %q", output.Text)
	}
}

func TestServedAndFullSheetExclusive(t *testing.T) {
	g, seenSet := fakeOperations(pyjson.New(), nil)
	if _, err := g.sheet(A{"served": grammar.Bool(true), "full": grammar.Bool(true)}, nil); err == nil || !strings.Contains(err.Error(), "exclude each other") {
		t.Errorf("attendu le refus d'usage : %v", err)
	}
	if len(*seenSet) != 0 {
		t.Errorf("aucun appel attendu : %+v", *seenSet)
	}
}

// `agora fiche` adds the connector's "Réveil" line for the session (the
// server no longer says it), like the hook; `--servie` returns the welcome
// sheet as is, adding nothing.
func TestSheetWithConnectorWakeup(t *testing.T) {
	g, _ := fakeOperations(pyjson.O("text", "Odea — tu es z@host (Claude Code, dépôt agora), session « x » (n° 9).\nFinir : …\n"), nil)
	g.wakeupLines = func() []string {
		return []string{"Réveil : les messages de tes fils t'arrivent seuls, même au repos.",
			"Permissions de ton outil : bypassPermissions (celui du lancement)."}
	}
	output, err := g.sheet(A{"full": grammar.Bool(true)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "Odea — tu es z@host (Claude Code, dépôt agora), session « x » (n° 9).\nFinir : …\n" +
		"Réveil : les messages de tes fils t'arrivent seuls, même au repos.\n" +
		"Permissions de ton outil : bypassPermissions (celui du lancement)."
	if output.Text != want {
		t.Errorf("sortie :\n%q\nattendu :\n%q", output.Text, want)
	}
	g, _ = fakeOperations(pyjson.O("body", "servi\n", "tool", "claude-code", "served_at", "2026-10-20T19:31:00Z"), nil)
	g.wakeupLines = func() []string { t.Error("--servie : rien à ajouter"); return nil }
	if _, err := g.sheet(A{"served": grammar.Bool(true)}, nil); err != nil {
		t.Fatal(err)
	}
}
