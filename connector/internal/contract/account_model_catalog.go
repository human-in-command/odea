package contract

type AccountModelCatalog interface {
	CatalogModelsForAccount(provider, accountKey, accountType string) []CatalogModel
}
