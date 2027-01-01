package domain

import (
	"slices"
	"testing"

	"odea/shared/apiv3"
)

func TestTheContractListsEveryGestureThatCanWaitForAnAgreement(t *testing.T) {
	never := []StructureGestureKind{StructureGestureQuestionOwner, StructureGestureChangeLevel, StructureGestureReply, StructureGestureAlertAbove}
	for _, kind := range AllStructureGestureKinds() {
		if listed := apiv3.StructureGestureKind(kind).Valid(); listed == slices.Contains(never, kind) {
			t.Errorf("the gesture %s is in the contract: %v", kind, listed)
		}
	}
	if listed := apiv3.AllStructureGestureKinds(); len(listed)+len(never) != len(AllStructureGestureKinds()) {
		t.Errorf("%d gestures in the contract, %d that never wait", len(listed), len(never))
	}
}
