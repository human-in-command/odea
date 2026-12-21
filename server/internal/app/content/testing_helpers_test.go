package content

import (
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

type testAllContentPorts interface {
	contentports.ThreadScopeRepository
	contentports.DocumentRepository
	contentports.AttachmentRepository
	contentports.AttachmentArchiveRepository
	contentports.DeckRepository
	contentports.DeckReadStateRepository
	contentports.BlockCoreRepository
	contentports.BlockReadRepository
	contentports.BlockMoveRepository
	contentports.BlockPanelRepository
	contentports.BlockArchiveRepository
	contentports.BlockCorrectionRepository
	contentports.ProposalAcceptRepository
	contentports.BlockEditRepository
	contentports.DeckFileMessageRepository
	contentports.DeckInsertRepository
	contentports.DeckReviewRepository
	contentports.DeckThreadRepository
	contentports.BreadcrumbRepository
	contentports.GatewayRepository
	contentports.GatewayProposalRepository
	contentports.ProposalRepository
	contentports.RemarkRepository
	contentports.RemarkResolveRepository
	contentports.SecretRepository
	contentports.SupportRepository
	contentports.WarningRepository
	contentports.UIDocumentActionsRepository
	contentports.UIDocumentsReadRepository
}

// newTestService wires Service with every content port implemented by repo.
func newTestService(tx ports.TxManager, repo any, objects ports.ObjectStore, clk ports.Clock, secretKeys domain.SecretKeyRing) *Service {
	var stores Stores
	if repo != nil {
		stores.Threads, _ = repo.(contentports.ThreadScopeRepository)
		stores.Documents, _ = repo.(contentports.DocumentRepository)
		stores.Attachments, _ = repo.(contentports.AttachmentRepository)
		stores.AttachmentArchive, _ = repo.(contentports.AttachmentArchiveRepository)
		stores.Decks, _ = repo.(contentports.DeckRepository)
		stores.DeckReads, _ = repo.(contentports.DeckReadStateRepository)
		stores.Blocks, _ = repo.(contentports.BlockCoreRepository)
		stores.BlockReads, _ = repo.(contentports.BlockReadRepository)
		stores.BlockMoves, _ = repo.(contentports.BlockMoveRepository)
		stores.BlockPanels, _ = repo.(contentports.BlockPanelRepository)
		stores.BlockArchives, _ = repo.(contentports.BlockArchiveRepository)
		stores.BlockCorrections, _ = repo.(contentports.BlockCorrectionRepository)
		stores.ProposalAccepts, _ = repo.(contentports.ProposalAcceptRepository)
		stores.BlockEdits, _ = repo.(contentports.BlockEditRepository)
		stores.DeckFileMessages, _ = repo.(contentports.DeckFileMessageRepository)
		stores.DeckInserts, _ = repo.(contentports.DeckInsertRepository)
		stores.DeckReviews, _ = repo.(contentports.DeckReviewRepository)
		stores.DeckThreads, _ = repo.(contentports.DeckThreadRepository)
		stores.Breadcrumbs, _ = repo.(contentports.BreadcrumbRepository)
		stores.Gateways, _ = repo.(contentports.GatewayRepository)
		stores.GatewayProposals, _ = repo.(contentports.GatewayProposalRepository)
		stores.Proposals, _ = repo.(contentports.ProposalRepository)
		stores.Remarks, _ = repo.(contentports.RemarkRepository)
		stores.RemarkResolves, _ = repo.(contentports.RemarkResolveRepository)
		stores.Secrets, _ = repo.(contentports.SecretRepository)
		stores.Support, _ = repo.(contentports.SupportRepository)
		stores.Warnings, _ = repo.(contentports.WarningRepository)
		stores.UIDocActions, _ = repo.(contentports.UIDocumentActionsRepository)
		stores.UIDocReads, _ = repo.(contentports.UIDocumentsReadRepository)
	}
	return NewService(tx, stores, objects, clk, secretKeys)
}
