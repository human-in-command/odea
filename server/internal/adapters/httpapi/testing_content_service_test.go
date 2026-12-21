package httpapi

import (
	contenthttp "odea/server/internal/adapters/httpapi/content"
	"odea/server/internal/adapters/httpapi/httpx"
	"odea/server/internal/adapters/postgres"
	contentapp "odea/server/internal/app/content"
	"odea/server/internal/domain"
	"odea/server/internal/ports"
)

// newTestContentService wires the content service with every port served by repo,
// matching the production wiring.
func newTestContentService(tx ports.TxManager, repo *postgres.ContentRepo, objects ports.ObjectStore, clk ports.Clock, secretKeys domain.SecretKeyRing) *contentapp.Service {
	var stores contentapp.Stores
	if repo != nil {
		stores = contentapp.Stores{
			Threads:            repo,
			ThreadAgents:       repo,
			ThreadMessages:     repo,
			Documents:          repo,
			Attachments:        repo,
			AttachmentArchive:  repo,
			Decks:              repo,
			DeckLifecycle:      repo,
			DeckMetadata:       repo,
			DeckReads:          repo,
			Blocks:             repo,
			BlockFeedback:      repo,
			BlockReads:         repo,
			BlockMoves:         repo,
			BlockPanels:        repo,
			BlockArchives:      repo,
			BlockCorrections:   repo,
			ProposalAccepts:    repo,
			BlockEditReads:     repo,
			BlockEditWrites:    repo,
			DeckFileMessages:   repo,
			DeckSectionInserts: repo,
			DeckFileInserts:    repo,
			DeckReviews:        repo,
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
			Support:            repo,
			Warnings:           repo,
			UIDocActions:       repo,
			UIDocVisits:        repo,
			UIDocReads:         repo,
		}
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
