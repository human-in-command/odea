package testhttp

import (
	"odea/server/internal/adapters/postgres"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// NewTestContentService wires the content service with every port served by repo,
// matching the production wiring.
func NewTestContentService(tx ports.TxManager, repo *postgres.ContentRepo, objects ports.ObjectStore, clk ports.Clock, secretKeys domain.SecretKeyRing) *contentapp.Service {
	var stores contentapp.Stores
	if repo != nil {
		stores = contentapp.Stores{
			Threads:            repo,
			ThreadAgents:       repo,
			ThreadMessages:     repo,
			Documents:          repo,
			Attachments:        repo,
			AttachmentArchive:  repo,
			AttachmentShare:    repo,
			Decks:              repo,
			CrewPins:           repo,
			ThreadItems:        repo,
			DeckBulk:           repo,
			DeckLifecycle:      repo,
			DeckMetadata:       repo,
			DeckReads:          repo,
			Blocks:             repo,
			BlockFeedback:      repo,
			BlockReads:         repo,
			BlockMoves:         repo,
			BlockPanels:        repo,
			PanelClaims:        repo,
			BlockArchives:      repo,
			ProposalAccepts:    repo,
			BlockEditReads:     repo,
			BlockEditWrites:    repo,
			DeckFileMessages:   repo,
			DeckSectionInserts: repo,
			DeckFileInserts:    repo,
			DeckReviews:        repo,
			DeckCorrections:    repo,
			RoundAnswers:       repo,
			DeckFavorites:      repo,
			DeckThreadPolicies: repo,
			DeckThreadLinks:    repo,
			DeckThreadWrites:   repo,
			Breadcrumbs:        repo,
			GatewayRuntime:     repo,
			GatewayManage:      repo,
			GatewayProposals:   repo,
			GatewayMessages:    repo,
			Proposals:          repo,
			RemarkReads:        repo,
			RemarkWrites:       repo,
			RemarkResolves:     repo,
			Secrets:            repo,
			HumanSecrets:       repo,
			SecretShares:       repo,
			SecretApprovals:    repo,
			Support:            repo,
			Warnings:           repo,
			UIDocActions:       repo,
			UIDocVisits:        repo,
			UIDocReads:         repo,
		}
	}
	return contentapp.NewService(tx, stores, objects, clk, secretKeys)
}
