package machine

import "testing"

func TestBrowserApproved(t *testing.T) {
	cases := map[string]string{
		"/h/a":          "confirmed",
		"/h/non":        "excluded",
		"/x/oui":        "confirmed",
		"/h/a/sous":     "excluded",
		`c:\src\w`:      "confirmed",
		`c:\src\w\sous`: "excluded",
		`d:\work\repo`:  "confirmed",
	}
	trust := []string{"/h", `C:\Sources`}
	approved := func(path string) bool {
		k := RepositoryKey(path)
		if k == "" {
			return false
		}
		switch cases[k] {
		case "confirmed":
			return true
		case "excluded":
			return false
		}
		_, ok := UnderRepositoryRoot(path, trust)
		return ok
	}
	declared := []string{"/h/a", "/h/non", "/x/oui", "/x/autre", "/h/a/sous",
		`C:\Src\W`, `C:\Src\W\Sous`, `D:\Work\Repo`}

	if approved("/x/oui/src") {
		t.Fatal("le sous-dossier n'est pas approuvé par son propre chemin")
	}
	if !approved("/h/non/src") {
		t.Fatal("sans le dépôt contenant, la racine de confiance approuverait le sous-dossier")
	}

	for path, expected := range map[string]bool{
		"/h/a/src":         true,
		"/x/oui/src":       true,
		"/x/autre/src":     false,
		"/h/non/src":       false,
		"/h/neuf":          true,
		"/x/neuf":          false,
		"/x/ouiplus/src":   false,
		"/h/a/autre":       true,
		"/h/a/sous/x":      false,
		`C:\Src\W\bidule`:  true,
		`c:/src/w/autre`:   true,
		`c:/src/w/SOUS/x`:  false,
		`d:\work\repo\src`: true,
		`D:\Ailleurs\src`:  false,
		"/x/oui":           true,
	} {
		if g := BrowserApproved(path, declared, approved); g != expected {
			t.Errorf("ApprouveNavigateur(%q) = %v, attendu %v", path, g, expected)
		}
	}
	if BrowserApproved("/x/oui/src", declared, nil) {
		t.Error("sans juge : rien n'est approuvé")
	}
	if BrowserApproved("/h/neuf", nil, approved) != approved("/h/neuf") {
		t.Error("aucun dépôt déclaré : le juge tranche sur le chemin")
	}
}
