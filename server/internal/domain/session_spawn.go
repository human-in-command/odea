package domain

import "encoding/json"

func ParseActionLaunchLevel(paramsRaw []byte) string {
	if len(paramsRaw) == 0 {
		return ""
	}
	var params struct {
		Level string `json:"level"`
		Rank  int    `json:"rank"`
	}
	if json.Unmarshal(paramsRaw, &params) != nil {
		return ""
	}
	if rank, ref := ParseLevel(params.Level); ref == nil && rank > 0 {
		return LevelRoles[LevelOfRank(rank)]
	}
	if params.Rank > 0 {
		return LevelRoles[LevelOfRank(params.Rank)]
	}
	return ""
}

// A launch that recorded no model of its own cannot be told from a changed one, so it keeps nothing.
// Max is never kept: it is never taken back on its own.
func LaunchLevelKept(tool, model, effort string, launchParams []byte) string {
	level := ParseActionLaunchLevel(launchParams)
	if RankOfLaunchLevel(level) == 0 {
		return ""
	}
	var launched struct {
		Model     string `json:"model"`
		Reasoning string `json:"reasoning"`
	}
	if json.Unmarshal(launchParams, &launched) != nil {
		return ""
	}
	if IsToolOwnPick(launched.Model) {
		return ""
	}
	if DetectLaunchConfigDrift(tool, launched.Model, launched.Reasoning, model, effort) != nil {
		return ""
	}
	return level
}

func RankOfLaunchLevel(level string) int {
	rank, ref := ParseLevel(level)
	if ref != nil || rank <= 0 || rank >= MaxRank {
		return 0
	}
	return rank
}
