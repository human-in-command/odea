package apiv3

type MessageDetailResponse struct {
	MessagePageItem
	Thread  MessageDetailThread `json:"thread"`
	Answer  *RequestAnswer      `json:"answer,omitempty"`
	Removal *RequestRemoval     `json:"removal,omitempty"`
}
