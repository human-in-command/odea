package toolcompat

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"strconv"
)

type Feature string

const (
	FeatureMessaging     Feature = "messaging"
	FeatureBuiltinModels Feature = "builtin_models"
)

type listEntry struct {
	Tested struct {
		Min string `json:"min"`
		Max string `json:"max"`
	} `json:"tested"`
	Unavailable []struct {
		Below   string  `json:"below"`
		Feature Feature `json:"feature"`
	} `json:"unavailable"`
	SingleMajor bool `json:"single_major"`
}

//go:embed compatibility.json
var listFile []byte

var list = mustReadList(listFile)

func mustReadList(raw []byte) map[string]listEntry {
	out := map[string]listEntry{}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&out); err != nil {
		panic(fmt.Sprintf("compatibility list: %v", err))
	}
	return out
}

func Tested(tool string) VersionRange {
	r := list[tool].Tested
	return VersionRange{Min: r.Min, Max: r.Max}
}

func Since(tool string, feature Feature) string {
	for _, u := range list[tool].Unavailable {
		if u.Feature == feature {
			return u.Below
		}
	}
	return ""
}

const singleMajor = "all"

func Major(tool, version string) string {
	line, listed := list[tool]
	if !listed {
		return ""
	}
	if line.SingleMajor {
		return singleMajor
	}
	have, err := ParseVersion(version)
	if err != nil {
		return ""
	}
	return strconv.Itoa(have.Major)
}

// A newer release of a tested major is not a new major (#2322).
func NewMajor(tool, version string) bool {
	line := list[tool]
	if line.SingleMajor {
		return false
	}
	have, err := ParseVersion(version)
	if err != nil {
		return false
	}
	tested, err := ParseVersion(line.Tested.Max)
	return err == nil && have.Major > tested.Major
}

func ListedTools() []string {
	out := make([]string, 0, len(list))
	for tool := range list {
		out = append(out, tool)
	}
	return out
}
