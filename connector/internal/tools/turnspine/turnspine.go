// The on-disk state is part of the contract: the persisted-turn record keeps the same file names and JSON fields for every tool.
// A turn started by an older connector is re-adopted by the new one, not lost.
package turnspine

import (
	"time"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

type Turn interface {
	Finished() <-chan struct{}
	Result() (string, error)
	Errors() string
	Active() bool
	Stop() error
	// A wrapper that hides it does not compile.
	Fingerprint() (int, string, string)
}

// Called with the adapter's lock held whenever the spine holds it.
type Conv interface {
	SpineKey() string
	SpineName() string
	SpineTerminated() bool
	SpineTurn() Turn
	SetSpineTurn(Turn)
	SpinePersisted() *Persisted
	SetSpinePersisted(*Persisted)
	SpineAwaitsFirst() bool
	SetSpineAwaitsFirst(bool)
	// A readopted first turn must await its result while the tool has no durable session of its own.
	SpineFirstPending() bool
	SetSpineTurnSince(string)
	SetSpineTurnEnd(string)
	SpineAcks() []string
	SetSpineAcks([]string)
	SpineScopes() []string
	SetSpineScopes([]string)
}

type Spine[C Conv] interface {
	SpineLock()
	SpineUnlock()
	SpineJournal(format string, args ...any)
	SpineInBackground(fn func())
	SpinePersist()
	SpineGoos() string
	SpineMachine() contract.Machine
	SpineFollowStep() time.Duration
	SpineTurnsRoot() string
	SpineOffService() func(cmd []string, unit string) []string
	SpineScopeControl() machine.Scopes
	SpineWrap() func(argv []string, env *[]string) []string
	SpineStart() func(argv []string, folder string, env []string, input string) (Turn, error)
	SpineLaunchFile() func(argv []string, folder string, env []string, input, output, errs string) (Turn, error)
	SpineConvs() []C // call with the lock held
	SpineNowISO() string
	SpineRenderFirst(c C, output, errs string, startedAt time.Time, outputDir string)
	SpineRenderReadopted(c C, ev *Persisted, output, errs string, startedAt time.Time)
	SpineRestartDelivery(key string)
	// Called with no lock held, once awaitsFirst is false.
	SpineAfterFirst(c C)
	// Every turn's end, no lock held: also when the session was terminated during the turn.
	SpineAfterTurn(c C)
}

// A turn that must not hang forever: adapters without a watcher do not implement it.
type Watcher[C Conv] interface {
	SpineWatch(c C, ev *Persisted)
}
