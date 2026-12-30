package httpapi

import (
	contenthttp "odea/server/internal/adapters/httpapi/content"
	"odea/server/internal/adapters/httpapi/httpx"
)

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
		WakeHibernatedLine:         rt.wakeHibernatedLine,
		ListGuestMessageMeta:       rt.listGuestMessageMeta,
		LoadDeckReaders:            rt.loadDeckReaders,
	})
	return rt.contentHandler
}
