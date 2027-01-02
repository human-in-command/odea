package domain

import (
	"strings"
	"testing"
)

func TestOnlyAPlainYesOrNoDecidesAnAgreement(t *testing.T) {
	sessionActor := Actor{Kind: ActorSession, UserID: 1, SessionID: 10}
	operatorActor := Actor{Kind: ActorOperator, UserID: 1}
	for _, example := range []struct {
		actor              Actor
		said, reason       string
		isRead, isAccepted bool
	}{
		{sessionActor, "yes", "", true, true},
		{sessionActor, "no", "Still in use.", true, false},
		{sessionActor, "no", strings.Repeat("é", AgreementReasonMax), true, false},
		{sessionActor, "no", strings.Repeat("é", AgreementReasonMax+1), false, false},
		{operatorActor, "no", strings.Repeat("é", OperatorAgreementReasonMax), true, false},
		{operatorActor, "no", strings.Repeat("é", OperatorAgreementReasonMax+1), false, false},
		{sessionActor, "oui", "fine with me", false, false},
		{sessionActor, "YES", "fine with me", false, false},
		{sessionActor, "", "fine with me", false, false},
	} {
		answer, refusal := ReadAgreementAnswer(example.actor, example.said, example.reason)
		if (refusal == nil) != example.isRead || answer.IsAccepted != example.isAccepted {
			t.Errorf("%v %q gives %+v, %v", example.actor.Kind, example.said, answer.IsAccepted, refusal)
		}
	}
}
