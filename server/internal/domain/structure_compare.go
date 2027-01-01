package domain

import (
	"maps"
	"reflect"
	"slices"
)

func CompareStructures(former, next StructureSnapshot) StructureComparison {
	before, after := former.Structure, next.Structure
	changes := editedFields(StructureObjectStructure, "", []fieldEffect{
		{"name", widensWhen(before.Name != after.Name)},
		{"purpose", widensWhen(before.Purpose != after.Purpose)},
		{structureOtherField, widensWhen(hasOtherChange(before, after))},
	})
	changes = append(changes, compareSeats(before.Plan.Seats, after.Plan.Seats)...)
	changes = append(changes, comparePlanThreads(StructureObjectThread, before.Plan.Threads, after.Plan.Threads)...)
	changes = append(changes, comparePlanThreads(StructureObjectTemplate, before.Plan.Templates, after.Plan.Templates)...)
	changes = append(changes, compareDefaultDocuments(former.Documents, next.Documents)...)
	comparison := StructureComparison{
		Effect: StructureEffectNone, Changes: changes, Ready: seatsToBeReady(before.Plan, after.Plan),
	}
	for _, change := range changes {
		comparison.Effect = comparison.Effect.and(change.Effect)
	}
	if comparison.Effect == StructureEffectWidens {
		comparison.Approver = PlanPartyOwner
	}
	return comparison
}

const structureOtherField = "other"

func hasOtherChange(before, after Structure) bool {
	rest := after
	rest.Name, rest.Purpose, rest.Layout = before.Name, before.Purpose, before.Layout
	rest.Plan.Seats, rest.Plan.Threads, rest.Plan.Templates = before.Plan.Seats, before.Plan.Threads, before.Plan.Templates
	return !reflect.DeepEqual(before, rest)
}

type fieldEffect struct {
	field  string
	effect StructureEffect
}

func editedFields(object StructureObject, key string, fields []fieldEffect) []StructureChange {
	var changes []StructureChange
	for _, edited := range fields {
		if edited.effect != StructureEffectNone {
			changes = append(changes, StructureChange{
				Kind: StructureChangeEdited, Object: object, Key: key, Field: edited.field, Effect: edited.effect,
			})
		}
	}
	return changes
}

func compareDefaultDocuments(before, after map[PlanDocumentKey]int64) []StructureChange {
	every := maps.Clone(before)
	if every == nil {
		every = map[PlanDocumentKey]int64{}
	}
	maps.Copy(every, after)
	var changes []StructureChange
	for _, key := range slices.Sorted(maps.Keys(every)) {
		former, had := before[key]
		next, has := after[key]
		change := StructureChange{Object: StructureObjectDocument, Key: string(key), Effect: StructureEffectWidens}
		switch {
		case !had:
			change.Kind = StructureChangeAdded
		case !has:
			change.Kind = StructureChangeRemoved
		case former != next:
			change.Kind = StructureChangeEdited
			change.Field = "default"
		default:
			continue
		}
		changes = append(changes, change)
	}
	return changes
}

func compareSeats(before, after []Seat) []StructureChange {
	var changes []StructureChange
	former := StructurePlan{Seats: before}
	next := StructurePlan{Seats: after}
	for _, seat := range before {
		if _, kept := next.seat(seat.Key); !kept {
			changes = append(changes, StructureChange{
				Kind: StructureChangeRemoved, Object: StructureObjectSeat, Key: string(seat.Key), Effect: StructureEffectWidens,
			})
		}
	}
	for _, seat := range after {
		previous, known := former.seat(seat.Key)
		if !known {
			changes = append(changes, StructureChange{
				Kind: StructureChangeAdded, Object: StructureObjectSeat, Key: string(seat.Key), Effect: StructureEffectWidens,
			})
			continue
		}
		changes = append(changes, editedFields(StructureObjectSeat, string(seat.Key), compareSeat(previous, seat))...)
	}
	return changes
}

func comparePlanThreads(object StructureObject, before, after []PlanThread) []StructureChange {
	var changes []StructureChange
	for _, thread := range before {
		if findPlanThread(after, thread.Key).Key == "" {
			changes = append(changes, StructureChange{
				Kind: StructureChangeRemoved, Object: object, Key: string(thread.Key), Effect: StructureEffectWidens,
			})
		}
	}
	for _, thread := range after {
		previous := findPlanThread(before, thread.Key)
		if previous.Key == "" {
			changes = append(changes, StructureChange{
				Kind: StructureChangeAdded, Object: object, Key: string(thread.Key), Effect: StructureEffectWidens,
			})
			continue
		}
		changes = append(changes, editedFields(object, string(thread.Key), comparePlanThread(previous, thread))...)
	}
	return changes
}
