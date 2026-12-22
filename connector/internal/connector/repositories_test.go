package connector

import (
	"testing"

	"odea/connector/internal/pyjson"
)

// The checkboxes of repositories arrive in the served configuration
// (`depots`, by normalized key); only `confirme` is ticked.
func TestRepositoryChoices(t *testing.T) {
	cfg := pyjson.O("machine", "demo", "repositories", pyjson.O(
		`C:\Src\W`, "confirmed", "/h/a", "excluded", "/h/b", "confirmed", "/h/c", "detecte"))
	ch := ReadChoices(servedConfig(cfg))
	if len(ch["repositories"]) != 3 || ch["repositories"][`c:\src\w`] != "confirmed" {
		t.Fatalf("repositories read : %v", ch["repositories"])
	}
	c := &Connector{}
	c.ApplyConfig(servedConfig(cfg))
	for d, expected := range map[string]bool{
		`C:\Src\W`: true, "c:/src/w": true, "/h/b": true, "/h/b/": true,
		"/h/a": false, "/h/c": false, "/h/inconnu": false, "/": false,
	} {
		if g := c.RepositoryApproved(d); g != expected {
			t.Errorf("DepotApprouve(%q) = %v, attendu %v", d, g, expected)
		}
	}
	// a checkbox that changes is a configuration change
	if c.ApplyConfig(servedConfig(cfg)) {
		t.Fatal("même configuration : rien n'a changé")
	}
	if !c.ApplyConfig(servedConfig(pyjson.O("machine", "demo", "repositories", pyjson.O("/h/b", "excluded")))) {
		t.Fatal("une case décochée est un changement")
	}
	if c.RepositoryApproved("/h/b") {
		t.Fatal("décoché")
	}
}

// B: under a confirmed root that carries the "trust new repositories"
// option, any repository is approved without an action, except an explicitly
// unticked one.
func TestApprovalByRoot(t *testing.T) {
	c := &Connector{}
	c.ApplyConfig(servedConfig(pyjson.O("machine", "m",
		"roots", pyjson.O("/h", "confirmed", "/x", "confirmed", "/z", "excluded", `C:\Sources`, "confirmed"),
		"trusted_roots", pyjson.O("/h", "confirmed", "/x", "excluded", "/z", "confirmed", `C:\Sources`, "confirmed"),
		"repositories", pyjson.O("/h/non", "excluded", "/x/oui", "confirmed"))))
	for d, expected := range map[string]bool{
		"/h/a": true, "/h/neuf/sous": true, `C:\Sources\Agregio\dispatch`: true,
		"/h/non": false, "/x/oui": true, "/x/autre": false, "/z/a": false, "/hh/a": false,
	} {
		if g := c.RepositoryApproved(d); g != expected {
			t.Errorf("DepotApprouve(%q) = %v, attendu %v", d, g, expected)
		}
	}
	// the option that changes is a configuration change
	if !c.ApplyConfig(servedConfig(pyjson.O("machine", "m", "roots", pyjson.O("/h", "confirmed")))) {
		t.Fatal("option retirée : changement")
	}
	if c.RepositoryApproved("/h/a") {
		t.Fatal("sans l'option : à approuver")
	}
}
