package delivery

import (
	"strings"
	"testing"
)

func TestAnswerLineAsksWhatTheAuthorDoes(t *testing.T) {
	t.Parallel()
	answered := Message{Kind: "message", ID: "5", Thread: "12", Author: "Odea", Content: "Alice sent feedback", System: true, CarriesAnswer: true}
	got := Format(answered, false, true, "commande")
	if strings.Contains(got, NoReply) || !strings.Contains(got, "Say in the thread what you do with it: odea write 12") {
		t.Errorf("answer line:\n%s", got)
	}
	answered.CarriesAnswer = false
	if got := Format(answered, false, true, "commande"); !strings.Contains(got, NoReply) {
		t.Errorf("other system line:\n%s", got)
	}
}
