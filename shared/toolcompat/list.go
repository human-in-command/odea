package toolcompat

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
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

func ListedTools() []string {
	out := make([]string, 0, len(list))
	for tool := range list {
		out = append(out, tool)
	}
	return out
}
