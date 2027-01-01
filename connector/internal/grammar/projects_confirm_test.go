package grammar

import "testing"

// After a 409, `what_to_do` asks for a resend with `--confirm`: the flag must reach the command.
func TestProjectsPresenceAcceptsConfirm(t *testing.T) {
	g := testGrammar(t)
	req, err := g.Parse([]string{"projects", "presence", "app", "--path", "/srv/app", "--confirm"})
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if !req.Args.Bool("confirm") {
		t.Fatalf("confirm = false, args %+v", req.Args)
	}
	if got := req.Args.String("path"); got != "/srv/app" {
		t.Fatalf("path = %q", got)
	}
	plain, err := g.Parse([]string{"projects", "presence", "app", "--path", "/srv/app"})
	if err != nil {
		t.Fatalf("Parse without the flag: %v", err)
	}
	if plain.Args.Bool("confirm") {
		t.Fatal("confirm must be false when the flag is absent")
	}
}
