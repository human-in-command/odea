package orchestration_test

import (
	"fmt"
	"time"

	orchestrationapp "odea/server/internal/app/orchestration"
)

var _ = fmt.Sprintf

func waitInput(waitSeconds int) orchestrationapp.ConnectorDeliveryWaitInput {
	return orchestrationapp.ConnectorDeliveryWaitInput{Wait: time.Duration(waitSeconds) * time.Second, Limit: 10}
}
