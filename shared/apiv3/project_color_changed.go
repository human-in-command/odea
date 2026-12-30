package apiv3

type ProjectColorChanged struct {
	ProjectID   int64            `json:"project_id"`
	DisplayName string           `json:"display_name"`
	Color       ProjectColorName `json:"color"`
	Slot        int              `json:"slot"`
	AlsoWornBy  []string         `json:"also_worn_by"`
}
