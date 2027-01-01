package ui

import "odea/server/internal/adapters/httpapi/httpx"

type creditAmountField struct {
	httpx.OptionalNull[float64]
}

type renewalField struct {
	httpx.OptionalNull[string]
}

func (*creditAmountField) OpenAPIRequestType() string { return "number|null" }

func (*renewalField) OpenAPIRequestType() string { return "string|null" }
