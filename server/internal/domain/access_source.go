package domain

import "odea/shared/apiv3"

type AccessSource = apiv3.AccessSource

const (
	AccessSourceOdeaSecret      = apiv3.AccessSourceOdeaSecret
	AccessSourceToolCredentials = apiv3.AccessSourceToolCredentials
	AccessSourceEnvVar          = apiv3.AccessSourceEnvVar
	AccessSourceKeyFile         = apiv3.AccessSourceKeyFile
	AccessSourceLocalEndpoint   = apiv3.AccessSourceLocalEndpoint
	AccessSourceKeyless         = apiv3.AccessSourceKeyless
)

func AllAccessSources() []AccessSource { return apiv3.AllAccessSources() }
