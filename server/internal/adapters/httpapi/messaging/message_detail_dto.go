package messaging

import "odea/shared/apiv3"

type messageDetailResponse struct {
	messageItemResponse
	Thread  apiv3.MessageDetailThread `json:"thread"`
	Answer  *apiv3.RequestAnswer      `json:"answer,omitempty"`
	Removal *apiv3.RequestRemoval     `json:"removal,omitempty"`
}
