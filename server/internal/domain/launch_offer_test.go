package domain

import (
	"reflect"
	"testing"

	"odea/shared/apiv3"
)

// The machines that can take the launch come first, then by name: the load never
// ranks them.
func TestSortLaunchOffers(t *testing.T) {
	low, high := 1.0, 90.0
	load := func(cpu *float64) *apiv3.MachineLoad {
		return &apiv3.MachineLoad{State: apiv3.MachineLoadFresh, Last: &apiv3.MachineLoadMinute{CPUPercent: cpu}}
	}
	offers := []apiv3.LaunchOffer{
		{Machine: "a", Missing: []apiv3.LaunchMissing{{Code: apiv3.LaunchMissingOffline}}},
		{Machine: "c", Load: load(&low)},
		{Machine: "b", Load: load(&high)},
	}
	SortLaunchOffers(offers)
	var got []string
	for _, o := range offers {
		got = append(got, o.Machine)
	}
	if !reflect.DeepEqual(got, []string{"b", "c", "a"}) {
		t.Fatalf("order = %v", got)
	}
}
