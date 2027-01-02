package domain

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"

	"odea/shared/apiv3"
)

type StructureReplayMapping struct {
	Sessions map[string]SeatKey      `json:"sessions"`
	Threads  map[int64]PlanThreadKey `json:"threads"`
}

func ReadStructureReplayMapping(text []byte, plan StructurePlan) (StructureReplayMapping, *Refusal) {
	var mapping StructureReplayMapping
	decoder := json.NewDecoder(bytes.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&mapping); err != nil {
		return StructureReplayMapping{}, mappingRefusal("The mapping cannot be read: " + err.Error() + ".")
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return StructureReplayMapping{}, mappingRefusal("The mapping cannot be read: something follows it.")
	}
	if len(mapping.Sessions) == 0 {
		return StructureReplayMapping{}, mappingRefusal("The mapping gives no session a seat.")
	}
	for _, code := range slices.Sorted(maps.Keys(mapping.Sessions)) {
		if _, known := plan.seat(mapping.Sessions[code]); !known {
			return StructureReplayMapping{}, mappingRefusal(
				fmt.Sprintf("Session %q is given seat %q, which the plan does not have.", code, mapping.Sessions[code]))
		}
	}
	for _, thread := range slices.Sorted(maps.Keys(mapping.Threads)) {
		key := mapping.Threads[thread]
		if key != "" && findPlanThread(plan.Threads, key).Key == "" && findPlanThread(plan.Templates, key).Key == "" {
			return StructureReplayMapping{}, mappingRefusal(
				fmt.Sprintf("Thread %d is given %q, which is neither a thread nor a template of the plan.", thread, key))
		}
	}
	return mapping, nil
}

func mappingRefusal(why string) *Refusal {
	return InvalidInput(apiv3.CodeInvalidField, why,
		`Give {"sessions": {"<code>": "<seat>"}, "threads": {"<number>": "<thread or template>"}}. An empty template means that the plan foresees no such thread.`,
		apiv3.FieldProblem{Name: "mapping", Problem: why}).WithResource("mapping", "")
}
