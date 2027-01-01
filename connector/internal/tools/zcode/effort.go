// The level applies to the live engine between two turns: its effect shows on the next turn, and the `variant`
// measurement only moves when a turn returns.
package zcode

import (
	"odea/connector/internal/contract"
)

// The engine of an adopted conversation is not Odea's: the action is refused on the fly.
const notHeld = "conversation not held by Odea: effort cannot be changed live here"

// A nil session (declaration of an installation: the capability has installation scope) says nothing: the action is
// offered there, its refusals are met when performing it.
func (z *ZCode) SetReasoningCondition(s *contract.LocalSession) string {
	if s == nil || s.Key == "" {
		return ""
	}
	if !z.heldByAgora(s.Key) {
		return notHeld
	}
	return ""
}

func (z *ZCode) heldByAgora(key string) bool {
	z.lmu.Lock()
	defer z.lmu.Unlock()
	r := z.byKey(key)
	return r != nil && r.Hold && !r.Terminated
}

// Refused while a turn is in flight (the engine may refuse it mid-turn) or when the conversation is not held.
// The engine's refusal (level not allowed by the served model) goes up as is: the creation settings are no longer there to judge before calling.
func (z *ZCode) SetReasoning(s *contract.LocalSession, level string) error {
	if s == nil || s.Key == "" {
		return contract.NewRefusal("ZCode session without key: effort cannot be changed live here")
	}
	z.lmu.Lock()
	r := z.byKey(s.Key)
	held := r != nil && r.Hold && !r.Terminated
	var folder string
	var firstInFlight bool
	if held {
		folder, firstInFlight = r.Folder, r.FirstInFlight
	}
	z.lmu.Unlock()
	if !held {
		return contract.NewRefusal("%s", notHeld)
	}
	if firstInFlight || z.turnInFlightIn(folder, s.Key) {
		return contract.NewRefusal("turn in flight (up to ~40 min): retry afterwards")
	}
	mt, err := z.engineOf(folder)
	if err != nil {
		return contract.NewFailure("ZCode engine unavailable: %v", err)
	}
	if err := setLevel(mt.m, s.Key, level); err != nil {
		return contract.NewFailure("moteur ZCode : %v", err)
	}
	return nil
}

func (z *ZCode) turnInFlightIn(folder, key string) bool {
	z.holding.mu.Lock()
	mt := z.holding.byFolder[folder]
	z.holding.mu.Unlock()
	if mt == nil {
		return false
	}
	mt.mu.Lock()
	defer mt.mu.Unlock()
	_, inFlight := mt.ends[key]
	return inFlight
}
