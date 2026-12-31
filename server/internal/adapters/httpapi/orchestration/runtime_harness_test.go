package orchestration_test

import (
	"fmt"
	"time"

	runtimeapp "odea/server/internal/app/runtime"
)

var _ = fmt.Sprintf

func waitInput(waitSeconds int) runtimeapp.ConnectorDeliveryWaitInput {
	return runtimeapp.ConnectorDeliveryWaitInput{Wait: time.Duration(waitSeconds) * time.Second, Limit: 10}
}
