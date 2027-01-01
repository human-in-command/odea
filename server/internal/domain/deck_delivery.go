package domain

import (
	"fmt"
	"time"

	"odea/shared/apiv3"
)

func DraftPanels(blocks []Block, now time.Time) []Block {
	var drafts []Block
	for _, block := range blocks {
		if PanelProgressOf(block, now) != apiv3.PanelWritten {
			drafts = append(drafts, block)
		}
	}
	return drafts
}

func DraftInProgressRefusal(drafts []Block, now time.Time, writerName func(ActorIdentity) string) *Refusal {
	if len(drafts) == 0 {
		return nil
	}
	if writerName == nil {
		writerName = ActorIdentity.Handle
	}
	panels := make([]openDetails, 0, len(drafts))
	for _, draft := range drafts {
		entry := openDetails{"position": draft.Position, "progress": string(PanelProgressOf(draft, now))}
		if PanelProgressOf(draft, now) == apiv3.PanelWriting {
			entry["writer"] = writerName(draft.Claim.Writer)
			entry["writing_since"] = draft.Claim.Since.UTC().Format(time.RFC3339)
		}
		panels = append(panels, entry)
	}
	return PreFlightRequired(
		apiv3.CodeDraftInProgress,
		fmt.Sprintf("%d panel(s) of this document are not written yet: the human would receive an unfinished text.", len(drafts)),
		"Wait until every panel is written or released, or send the same call with confirm=true to deliver anyway.",
	).WithDetails(openDetails{"panels": panels})
}

func NotDocumentOwnerWarning(ownerAgent, callerAgent int64, callerSession *int64, chain []SessionChainLink) (DeckWarning, bool) {
	if callerAgent == ownerAgent || len(chain) == 0 {
		return DeckWarning{}, false
	}
	if callerSession != nil {
		for _, link := range chain {
			if link.SessionID == *callerSession {
				return DeckWarning{}, false
			}
		}
	}
	if _, alive := SessionToTell(chain); !alive {
		return DeckWarning{}, false
	}
	return DeckWarning{
		Code:    DeckWarningNotDocumentOwner,
		Message: "This document was delivered by someone other than its owner, whose session is still working. The delivery does not notify the owner: tell them in the thread if they need to know.",
	}, true
}
