package operations

import (
	"odea/connector/internal/grammar"
	"strings"
	"testing"

	"odea/connector/internal/v3fake"
	"odea/shared/apiv3"
)

// `agora acces <fil> libre|invitation` — PUT …/acces.
func TestAccess(t *testing.T) {
	for _, c := range []struct {
		name string
		a    A
		rep  apiv3.ThreadAccessSetResponse
		text string
	}{
		{"free", A{"thread": grammar.Int64(12), "access": grammar.Str("free")}, apiv3.ThreadAccessSetResponse{ID: 12, Changed: true},
			"ok thread 12 set open: any agent of the account can join it (odea join 12 \"why you enter\")"},
		{"invitation", A{"thread": grammar.Int64(12), "access": grammar.Str("invitation")}, apiv3.ThreadAccessSetResponse{ID: 12, Changed: true},
			"ok thread 12 set to invitation"},
		{"déjà", A{"thread": grammar.Int64(12), "access": grammar.Str("free")}, apiv3.ThreadAccessSetResponse{ID: 12},
			"ok thread 12: already free"},
	} {
		g, seenSet := fakeOperations(v3fake.JSON(c.rep), nil)
		output, err := Table["access"](g, c.a, nil)
		if err != nil {
			t.Fatalf("%s : %v", c.name, err)
		}
		if output.Text != c.text {
			t.Errorf("%s : %q", c.name, output.Text)
		}
		if len(*seenSet) != 1 || (*seenSet)[0].method != "PUT" || (*seenSet)[0].path != "/api/v3/threads/12/access" {
			t.Errorf("%s : appels %+v", c.name, *seenSet)
		}
	}
}

// An open thread: no request, the server's response refers to `agora
// join`.
func TestAskEntryFreeThread(t *testing.T) {
	g, _ := fakeOperations(v3fake.JSON(apiv3.JoinRequestCreatedResponse{ThreadID: 7, Free: true, Warned: []string{}}), nil)
	output, err := Table["request-join"](g, A{"thread": grammar.Int64(7), "reason": grammar.Str("j'apporte un avis")}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.Text, "odea join 7") || output.Code != 0 {
		t.Errorf("%q (code %d)", output.Text, output.Code)
	}
}
