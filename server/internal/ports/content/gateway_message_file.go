package content

type GatewayMessageFile struct {
	ID           int64   `json:"id"`
	Name         string  `json:"name"`
	ContentType  string  `json:"content_type"`
	ContentKeyID *string `json:"content_key_id"`
}
