package apiv3

import "slices"

type AccessSource string

const (
	AccessSourceOdeaSecret      AccessSource = "odea_secret"
	AccessSourceToolCredentials AccessSource = "tool_credentials"
	AccessSourceEnvVar          AccessSource = "env_var"
	AccessSourceKeyFile         AccessSource = "key_file"
	AccessSourceLocalEndpoint   AccessSource = "local_endpoint"
	AccessSourceKeyless         AccessSource = "keyless"
)

func AllAccessSources() []AccessSource {
	return []AccessSource{
		AccessSourceOdeaSecret,
		AccessSourceToolCredentials,
		AccessSourceEnvVar,
		AccessSourceKeyFile,
		AccessSourceLocalEndpoint,
		AccessSourceKeyless,
	}
}

func (source AccessSource) Valid() bool { return slices.Contains(AllAccessSources(), source) }
