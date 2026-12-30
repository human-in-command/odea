package contract

const catalogPlaceholder = "__odea_catalog__"

func CatalogPlaceholderSecret() AccountSecret { return NewAccountSecret(catalogPlaceholder) }
