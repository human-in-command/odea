package messaging

import (
	"context"
	"strings"
	"testing"

	"odea/server/internal/app/shared"
	"odea/server/internal/domain"
)

type crewOwnerRule struct {
	shared.GestureRule
	owner int64
}

func (rule crewOwnerRule) FindCrewOwner(context.Context, int64) int64 { return rule.owner }

func TestAnUnnamedRequestLeavesOutOnlyTheOwnerOfTheCrew(t *testing.T) {
	writer := domain.ThreadParticipant{AgentID: 1, AgentType: "claude-code", OwnerUserID: 7}
	desk := domain.ThreadParticipant{AgentID: 2, AgentType: "claude-code", OwnerUserID: 7}
	owner := domain.ThreadParticipant{AgentID: 3, AgentType: "human", OwnerUserID: 7}
	colleague := domain.ThreadParticipant{AgentID: 4, AgentType: "human", OwnerUserID: 8}
	for name, tc := range map[string]struct {
		rule      shared.GestureRule
		author    int64
		parts     []domain.ThreadParticipant
		left      int
		isLeftOut bool
	}{
		"the owner is left out, the seat stays":     {crewOwnerRule{owner: 7}, 1, []domain.ThreadParticipant{writer, desk, owner}, 2, true},
		"another person stays":                      {crewOwnerRule{owner: 7}, 1, []domain.ThreadParticipant{writer, colleague}, 2, false},
		"the owner who writes is not left out":      {crewOwnerRule{owner: 7}, 3, []domain.ThreadParticipant{owner, desk}, 2, false},
		"outside a crew in block nothing changes":   {crewOwnerRule{}, 1, []domain.ThreadParticipant{writer, owner}, 2, false},
		"without the rule of crews nothing changes": {nil, 1, []domain.ThreadParticipant{writer, owner}, 2, false},
	} {
		service := &Service{gestures: tc.rule}
		left, isLeftOut := service.leaveOwnerOut(t.Context(), 9, tc.author, tc.parts)
		if len(left) != tc.left || isLeftOut != tc.isLeftOut {
			t.Errorf("%s: %+v are asked, owner left out %v", name, left, isLeftOut)
		}
	}
}

func TestARequestThatOnlyTheOwnerCouldReceiveSaysToNameThem(t *testing.T) {
	if refusal := noRecipientLeft(9, true); !strings.Contains(refusal.WhatToDo, "Name the owner") {
		t.Errorf("the refusal advises %q", refusal.WhatToDo)
	}
	if refusal := noRecipientLeft(9, false); strings.Contains(refusal.Why+refusal.WhatToDo, "owner") {
		t.Errorf("outside a crew the refusal says %q, %q", refusal.Why, refusal.WhatToDo)
	}
}
