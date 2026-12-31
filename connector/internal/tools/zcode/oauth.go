package zcode

// The OAuth entries of the vault carry a family, `zai` or `bigmodel` (measured in zcode.cjs 0.17.0). The connector pushes only
// `zai` accounts; `bigmodel` is read only so as not to pick the wrong entry.

import (
	"strings"

	"odea/connector/internal/zcodevault"
)

type zcodeFamily string

const (
	zaiFamily      zcodeFamily = "zai"
	bigmodelFamily zcodeFamily = "bigmodel"
)

func familyOf(pid string) zcodeFamily {
	if strings.Contains(pid, "bigmodel") {
		return bigmodelFamily
	}
	return zaiFamily
}

func (f zcodeFamily) accessTokenEntry() string {
	if f == bigmodelFamily {
		return "oauth:bigmodel:access_token"
	}
	return zcodevault.ZaiAccessTokenEntry
}
