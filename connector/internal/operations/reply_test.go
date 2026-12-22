package operations

import (
	"odea/connector/internal/grammar"
	"odea/connector/internal/v3fake"
	"strings"
	"testing"

	"odea/connector/internal/pyjson"
)

// `odea bloc remarque --repond <n>` sends `repond`; the output says the
// answer on the passage, or that the target had none, and the server's
// reminder; reading says "sur le même passage que #n".

func TestBlockRemarkReplies(t *testing.T) {
	g, seenSet := fakeOperations(v3fake.Unserved(pyjson.O("remark", pyjson.O("id", int64(9)), "block_id", int64(412),
		"woken", nil, "replies_to", int64(7), "anchor_resumed", true, "reminder", nil), "reminder"), nil)
	output, err := g.block(A{"operation": grammar.Str("remark"), "thread": grammar.Int64(98), "n": grammar.Int64(412),
		"reply_to": grammar.Int64(7)}, txt("Allongé à cinq jours."))
	if err != nil || output.Text != "ok remark #9 on block #412 (reply to #7, on its passage) · thread 98" {
		t.Fatalf("%q / %v", output.Text, err)
	}
	if c := jsonBody((*seenSet)[0].body); c != `{"body": "Allongé à cinq jours.", "reply_ref": 7}` {
		t.Errorf("corps : %s", c)
	}
}

func TestBlockRemarkReplyWithoutAnchorAndReminder(t *testing.T) {
	g, _ := fakeOperations(v3fake.Unserved(pyjson.O("remark", pyjson.O("id", int64(9)), "block_id", int64(412),
		"woken", nil, "replies_to", int64(8), "anchor_resumed", false,
		"reminder", pyjson.O("text", "l'humain attend une réponse sur son passage : #7")), "reminder"), nil)
	output, err := g.block(A{"operation": grammar.Str("remark"), "thread": grammar.Int64(98), "n": grammar.Int64(412),
		"reply_to": grammar.Int64(8)}, txt("Vu."))
	if err != nil {
		t.Fatal(err)
	}
	expected := "ok remark #9 on block #412 · thread 98\n#8 does not quote a passage: reply without anchor\n" +
		"reminder: l'humain attend une réponse sur son passage : #7"
	if output.Text != expected {
		t.Errorf("%q", output.Text)
	}
}

func TestBlockReadSamePassage(t *testing.T) {
	b := block(412, 4)
	response := anchoredRemark("intact")
	response.Set("id", int64(9))
	response.Set("body", "Allongé.")
	b.Set("remarks", []any{anchoredRemark("intact"), response})
	g, _ := fakeOperations(b, nil)
	output, err := g.block(A{"operation": grammar.Str("read"), "thread": grammar.Int64(98), "n": grammar.Int64(412)}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.Text, "on \"le délai de trois jours\"\nTrop court.") ||
		!strings.Contains(output.Text, "on \"le délai de trois jours\" · on the same passage as #7\nAllongé.") {
		t.Errorf("%s", output.Text)
	}
}
