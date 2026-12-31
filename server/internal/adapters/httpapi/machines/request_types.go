package machines

// The request bodies of this package: openapi.v3.yaml is written from them.

type approveEnrollmentBody struct {
	_       struct{} `api:"name=ApproveBody,open"`
	Machine string   `json:"machine" api:"null"`
	Replace bool     `json:"replace" api:"default=false"`
}

type denyEnrollmentBody struct {
	_      struct{} `api:"name=ReasonBody,open"`
	Reason string   `json:"reason" api:"required,max=300,min=1"`
}

type revocationBody struct {
	_      struct{} `api:"name=RevocationIn"`
	Reason string   `json:"reason" api:"max=300,min=1,default=ancienne installation retirée"`
}

type enrollBody struct {
	_       struct{} `api:"name=EnrollBody,open"`
	Machine string   `json:"machine" api:"required"`
	Account string   `json:"account" api:"required,max=63,min=1"`
	Kind    string   `json:"kind" api:"enum=machine|application,default=machine"`
}

type exchangeBody struct {
	_       struct{} `api:"name=ExchangeIn"`
	Code    string   `json:"code" api:"required,max=40,min=1"`
	Machine string   `json:"machine" api:"null,max=63,min=1"`
}

type enrollTokenBody struct {
	_          struct{} `api:"name=TokenBody,open"`
	DeviceCode string   `json:"device_code" api:"required"`
}

type projectCommandsDecisionBody struct {
	_           struct{} `api:"name=ProjectCommandsDecisionIn"`
	MachineID   int64    `json:"machine_id" api:"required,min=1"`
	Folder      string   `json:"folder" api:"required,max=4096,min=1"`
	Fingerprint string   `json:"fingerprint" api:"required,max=64,min=1"`
}
