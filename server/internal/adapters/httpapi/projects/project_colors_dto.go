package projects

type projectColorJSON struct {
	ColorKey    string  `json:"color_key"`
	DisplayName string  `json:"display_name"`
	ColorSlot   int     `json:"color_slot"`
	ColorHex    *string `json:"color_hex"`
}

type projectColorsPayload struct {
	Items []projectColorJSON `json:"items"`
	Count int                `json:"count"`
}
