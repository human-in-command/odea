package httpx

import (
	"context"

	"odea/server/internal/domain"
)

func blockActorIdentities(block *domain.Block) []*domain.ActorIdentity {
	actors := []*domain.ActorIdentity{&block.Author, &block.Owner, &block.UpdatedByActor, &block.Claim.Writer}
	for i := range block.Remarks {
		actors = append(actors, &block.Remarks[i].Author)
	}
	for i := range block.OpenProposals {
		actors = append(actors, &block.OpenProposals[i].Author)
	}
	return actors
}

func MaskBlockIdentitiesForViewer(ctx context.Context, reads *ReadModel, viewerUserID int64, blocks ...*domain.Block) {
	var actors []*domain.ActorIdentity
	for _, block := range blocks {
		actors = append(actors, blockActorIdentities(block)...)
	}
	MaskActorIdentitiesForViewer(ctx, reads, viewerUserID, actors...)
}

func MaskDeckIdentitiesForViewer(ctx context.Context, reads *ReadModel, viewerUserID int64, deck *domain.Deck) {
	actors := []*domain.ActorIdentity{&deck.Owner}
	for i := range deck.GlobalRemarks {
		actors = append(actors, &deck.GlobalRemarks[i].Author)
	}
	for i := range deck.Blocks {
		actors = append(actors, blockActorIdentities(&deck.Blocks[i])...)
	}
	MaskActorIdentitiesForViewer(ctx, reads, viewerUserID, actors...)
}
