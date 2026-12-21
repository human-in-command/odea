package httpapi

import (
	contenthttp "odea/server/internal/adapters/httpapi/content"
	"odea/server/internal/adapters/httpapi/httpx"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
	contentports "odea/server/internal/ports/content"
)

// newTestContentService wires the content service with every port the stub or
// repository implements, matching the production wiring.
func newTestContentService(tx ports.TxManager, repo any, objects ports.ObjectStore, clk ports.Clock, secretKeys domain.SecretKeyRing) *contentapp.Service {
	var stores contentapp.Stores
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
	return contentapp.NewService(tx, stores, objects, clk, secretKeys)
}

func (rt *Router) registerTestContentRoutes() *contenthttp.Handler {
	if rt.thumbCache == nil {
		rt.thumbCache = httpx.NewThumbnailCache(httpx.DefaultThumbCacheMaxBytes, httpx.DefaultThumbCacheMaxEntries)
	}
	rt.contentHandler = contenthttp.Register(rt.mux, contenthttp.Deps{
		Clock:                      rt.deps.Clock,
		Logger:                     rt.deps.Logger,
		DBReady:                    rt.deps.DBReady,
		Ephemeral:                  rt.deps.Ephemeral,
		EventBus:                   rt.deps.EventBus,
		PublicURL:                  rt.deps.PublicURL,
		ThumbCache:                 rt.thumbCache,
		Content:                    rt.deps.Content,
		Reads:                      rt.reads(),
		LoadVisibleThread:          rt.loadVisibleThreadForContent,
		EnsureHumanAgent:           rt.ensureHumanAgent,
		LookupHumanDisplayName:     rt.lookupHumanDisplayName,
		PublishThreadMessageWakeup: rt.publishThreadMessageWakeup,
		WakeHibernatedThread:       rt.wakeHibernatedThread,
		ListGuestMessageMeta:       rt.listGuestMessageMeta,
	})
	return rt.contentHandler
}
