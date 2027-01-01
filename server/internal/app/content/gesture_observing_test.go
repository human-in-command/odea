package content

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"odea/server/internal/domain"
	contentports "odea/server/internal/ports/content"
)

type recordedRule struct{ asked []domain.AskedGesture }

func (rule *recordedRule) ObserveGesture(_ context.Context, asked domain.AskedGesture) error {
	rule.asked = append(rule.asked, asked)
	return nil
}

type choicePanel struct{ *panelStub }

func (choicePanel) GetBlock(context.Context, int64, int64) (domain.Block, error) {
	return domain.Block{ID: 3, DeckID: 5, Type: "text", Choices: twoChoices}, nil
}

var twoChoices = []domain.DeckChoice{{Key: "yes", Label: "Yes"}, {Key: "no", Label: "No"}}

func TestAChoiceOnADeliveredDocumentQuestionsTheOwner(t *testing.T) {
	t.Parallel()
	ctx, text := context.Background(), "Which one?"
	edit := func(raw *[]json.RawMessage) func(*Service, []domain.DeckChoice) error {
		return func(svc *Service, choices []domain.DeckChoice) error {
			svc.stores.BlockEditWrites = &draftEditStub{}
			return svc.writeBlockEdit(ctx, blockEditWrite{actor: theAuthor, deckID: 5, choices: choices, in: EditBlockInput{ThreadID: 10, BlockID: 3, Choices: raw}})
		}
	}
	paths := map[string]func(*Service, []domain.DeckChoice) error{
		"a block added": func(svc *Service, choices []domain.DeckChoice) error {
			_, err := svc.addBlockInTx(ctx, theAuthor, 10, 5, AddBlockInput{}, "text", choices, &text, nil, nil, 7, nil, time.Time{})
			return err
		},
		"a file added": func(svc *Service, choices []domain.DeckChoice) error {
			files := &deckInsertStubRepo{
				lock:      contentports.LockedBlockDeck{DeckID: 5, OriginID: 10, IsOrigin: true},
				deckState: string(domain.DeckStateDraft), deckRound: 1, insertedFileID: 9,
			}
			svc.stores.DeckSectionInserts, svc.stores.DeckFileInserts = files, files
			_, err := svc.DepositDeckFile(ctx, DepositDeckFileInput{Actor: theAuthor, ThreadID: 10, Deck: domain.Deck{ID: 5, ThreadID: 10}, AttachmentID: 300, Choices: choices})
			return err
		},
		"choices changed": edit(&[]json.RawMessage{}),
		"a block restored": func(svc *Service, choices []domain.DeckChoice) error {
			if len(choices) > 0 {
				svc.stores.Blocks = choicePanel{&panelStub{}}
			}
			return svc.ToggleBlockArchive(ctx, theAuthor, 10, 3, false, 0, 7, nil)
		},
	}
	ready := contentports.DeckVersion{State: domain.DeckStateReady, Round: 1}
	forAgents := ready
	forAgents.Seen.ForAgents = true
	for name, write := range paths {
		for state, tc := range map[string]struct {
			version contentports.DeckVersion
			choices []domain.DeckChoice
			want    int
		}{
			"delivered":            {ready, twoChoices, 1},
			"delivered, no choice": {ready, nil, 0},
			"a draft":              {contentports.DeckVersion{State: domain.DeckStateDraft, Round: 1}, twoChoices, 0},
			"delivered to agents":  {forAgents, twoChoices, 0},
		} {
			rule := &recordedRule{}
			svc := panelService(&panelStub{})
			svc.stores.DeckLifecycle = &roundOpenerStub{version: tc.version}
			svc.SetGestureObserver(rule)
			if err := write(svc, tc.choices); err != nil {
				t.Fatalf("%s, %s: %v", name, state, err)
			}
			if len(rule.asked) != tc.want {
				t.Errorf("%s, %s: asked %+v, want %d question", name, state, rule.asked, tc.want)
			}
			if tc.want == 1 && len(rule.asked) == 1 && (rule.asked[0].Kind != domain.StructureGestureQuestionOwner || rule.asked[0].Thread != 10) {
				t.Errorf("%s, %s: asked %+v", name, state, rule.asked[0])
			}
		}
	}
	rule, svc := &recordedRule{}, panelService(&panelStub{})
	svc.SetGestureObserver(rule)
	if err := edit(nil)(svc, twoChoices); err != nil || len(rule.asked) != 0 {
		t.Errorf("an edit that keeps the choices: asked %+v, %v", rule.asked, err)
	}
}
