package connector

import (
	"errors"
	"fmt"

	"odea/connector/internal/api"
	"odea/connector/internal/catalog"
	"odea/connector/internal/contract"
)

// A server older than the catalog answers 404: the cached snapshot (or the minimal adapter
// fallback) stays active, as when the server is unreachable.
func (c *Connector) RefreshCatalog() (bool, error) {
	if c == nil || c.Catalog == nil || c.URL == "" {
		return false, nil
	}
	changed, err := c.Catalog.Refresh(func(etag string) (api.ConditionalResponse, error) {
		cl := api.New(c.URL, c.theToken())
		var resp api.ConditionalResponse
		_, err := c.keepAccount(func() (any, error) {
			var callErr error
			resp, callErr = cl.GetConditional(catalog.Path, etag)
			return nil, callErr
		})
		return resp, err
	})
	if err != nil {
		var r *api.Refusal
		if errors.As(err, &r) && r.Code == 404 {
			if c.catalogLegacyOnce.CompareAndSwap(false, true) && c.Journal != nil {
				c.Journal("catalog: not served by Odea (legacy server) — keeping fallback")
			}
			return false, nil
		}
		return false, err
	}
	if changed && c.Journal != nil {
		if snap := c.Catalog.Snapshot(); snap != nil && snap.Version() != "" {
			c.Journal("catalog: updated (version " + snap.Version() + ")")
		}
	}
	return changed, nil
}

func (c *Connector) MaybeRefreshCatalog() bool {
	if c == nil || c.Catalog == nil || c.URL == "" || !c.Catalog.NeedsRefresh() {
		return false
	}
	changed, err := c.RefreshCatalog()
	if err != nil && c.Journal != nil {
		c.Journal(fmt.Sprintf("catalog: refresh deferred (%v) — keeping fallback", err))
	}
	return changed
}

func wireCatalogToTools(tools []contract.Tool, reader contract.CatalogReader) {
	for _, o := range tools {
		if cc, ok := o.(contract.CatalogConsumer); ok {
			cc.WireCatalog(reader)
		}
	}
}
