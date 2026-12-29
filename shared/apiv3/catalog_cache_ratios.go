package apiv3

type CatalogCacheRatios struct {
	Write5m *CatalogRatioRange `json:"write_5m,omitempty"`
	Write1h *CatalogRatioRange `json:"write_1h,omitempty"`
	Read    *CatalogRatioRange `json:"read,omitempty"`
}
