package content_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func (d readerDeck) panelNow(t *testing.T) (round any, panel map[string]any) {
	t.Helper()
	read := d.read(t)
	blocks, _ := read["blocks"].([]any)
	for _, item := range blocks {
		if block, _ := item.(map[string]any); block["id"] == float64(d.panel) {
			return read["round"], block
		}
	}
	t.Fatalf("panel %d is not in the deck: %v", d.panel, blocks)
	return nil, nil
}

func (d readerDeck) correct(t *testing.T, content string) (from, to int) {
	t.Helper()
	_, panel := d.panelNow(t)
	version, _ := panel["version"].(float64)
	written := d.call(t, http.MethodPatch, fmt.Sprintf("%s/blocks/%d", d.base, d.panel),
		map[string]any{"version": version, "content": content})
	newVersion, _ := written["version"].(float64)
	return int(version), int(newVersion)
}

func (d readerDeck) sentMessage(t *testing.T) string {
	t.Helper()
	sent := d.send(t)
	if sent["already_sent"] != false || sent["message_id"] == nil {
		t.Fatalf("a correction alone must be sent: %v", sent)
	}
	var content string
	if err := d.env.pool.QueryRow(context.Background(), `SELECT content FROM messages WHERE id = $1`,
		int64(sent["message_id"].(float64))).Scan(&content); err != nil {
		t.Fatal(err)
	}
	return content
}

func TestTheAnswerNamesEachPanelCorrectedByHandSinceTheLastOne(t *testing.T) {
	colours := newReaderDeck(t)
	colours.choose(t, "", "kept")
	colours.send(t)
	round, _ := colours.panelNow(t)

	firstFrom, firstTo := colours.correct(t, "One, by hand")
	first := colours.sentMessage(t)
	firstRange := fmt.Sprintf("v%d → v%d", firstFrom, firstTo)
	named := fmt.Sprintf("`#%d`", colours.panel)
	if !strings.Contains(first, "Corrected by hand (1)") || !strings.Contains(first, named) || !strings.Contains(first, firstRange) {
		t.Fatalf("the answer must name panel %s and %s: %q", named, firstRange, first)
	}

	secondFrom, secondTo := colours.correct(t, "One, by hand, twice")
	roundAfter, panel := colours.panelNow(t)
	if roundAfter != round || panel["status"] != "kept" {
		t.Errorf("a correction keeps the version and the choice: round %v then %v, status %v", round, roundAfter, panel["status"])
	}
	correction, _ := panel["correction"].(map[string]any)
	if correction["content"] != "One, by hand" || correction["from_version"] != float64(secondFrom) {
		t.Errorf("only the change after the answer is pending: %v", correction)
	}
	second := colours.sentMessage(t)
	secondRange := fmt.Sprintf("v%d → v%d", secondFrom, secondTo)
	if !strings.Contains(second, "Corrected by hand (1)") || !strings.Contains(second, secondRange) || strings.Contains(second, firstRange) {
		t.Fatalf("the second answer must count %s alone: %q", secondRange, second)
	}
	if _, after := colours.panelNow(t); after["correction"] != nil {
		t.Errorf("nothing stays pending once sent: %v", after["correction"])
	}
}
