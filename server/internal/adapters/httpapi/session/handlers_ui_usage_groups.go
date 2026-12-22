package session

import (
	"fmt"
	"sort"

	"odea/server/internal/domain"
	"odea/shared/apiv3"
)

func buildUsageNamedGroups(src map[string]*usageAgg, repoSlots map[string]int, withRepoColor bool, limit int) []uiUsageNamedGroup {
	type kv struct {
		name string
		agg  *usageAgg
	}
	list := make([]kv, 0, len(src))
	for k, v := range src {
		list = append(list, kv{name: k, agg: v})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].agg.tokens != list[j].agg.tokens {
			return list[i].agg.tokens > list[j].agg.tokens
		}
		return list[i].name < list[j].name
	})
	if len(list) > limit {
		list = list[:limit]
	}
	out := make([]uiUsageNamedGroup, 0, len(list))
	for _, item := range list {
		var colorVal *int
		if withRepoColor {
			if slot, ok := repoSlots[item.name]; ok {
				slot := slot
				colorVal = &slot
			}
		}
		out = append(out, uiUsageNamedGroup{
			Name:            item.name,
			Sessions:        item.agg.sessions,
			Tokens:          item.agg.tokens,
			Requests:        item.agg.requests,
			RequestsMeasure: apiv3.MeasureStateOf(item.agg.reqReported),
			Color:           colorVal,
		})
	}
	return out
}

func buildUsageThreadGroups(threadAgg map[int64]*usageAgg, threadSubjects map[int64]string, limit int) []uiUsageThreadGroup {
	type tidKV struct {
		id  int64
		agg *usageAgg
	}
	tidList := make([]tidKV, 0, len(threadAgg))
	for tid, v := range threadAgg {
		tidList = append(tidList, tidKV{id: tid, agg: v})
	}
	sort.Slice(tidList, func(i, j int) bool {
		if tidList[i].agg.tokens != tidList[j].agg.tokens {
			return tidList[i].agg.tokens > tidList[j].agg.tokens
		}
		return tidList[i].id < tidList[j].id
	})
	if len(tidList) > limit {
		tidList = tidList[:limit]
	}
	out := make([]uiUsageThreadGroup, 0, len(tidList))
	for _, item := range tidList {
		subj := threadSubjects[item.id]
		if subj == "" {
			subj = fmt.Sprintf("thread %d", item.id)
		}
		out = append(out, uiUsageThreadGroup{
			ID:              item.id,
			Subject:         subj,
			Sessions:        item.agg.sessions,
			Tokens:          item.agg.tokens,
			Requests:        item.agg.requests,
			RequestsMeasure: apiv3.MeasureStateOf(item.agg.reqReported),
		})
	}
	return out
}

func buildUsageModelGroups(modelInputs []domain.UsageSessionModelInput, limit int) []uiUsageModelGroup {
	modelBreakdown := domain.BuildModelReasoningBreakdown(modelInputs, limit)
	out := make([]uiUsageModelGroup, 0, len(modelBreakdown))
	for _, mb := range modelBreakdown {
		out = append(out, uiUsageModelGroup{
			Name:            mb.Name,
			Reasoning:       usageStrPtr(mb.Reasoning),
			Sessions:        mb.Sessions,
			Tokens:          mb.Tokens,
			Requests:        mb.Requests,
			RequestsMeasure: mb.RequestsMeasure,
		})
	}
	return out
}
