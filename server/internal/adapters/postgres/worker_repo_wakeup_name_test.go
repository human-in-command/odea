package postgres

import (
	"reflect"
	"testing"

	"github.com/jackc/pgx/v5"
)

// wakeupNameRows is one due wake-up row: it fills the name, the machine and the
// agent type of the setter, and leaves the other columns at zero.
type wakeupNameRows struct {
	pgx.Rows
	setter []string
	read   bool
}

func (r *wakeupNameRows) Next() bool {
	next := !r.read
	r.read = true
	return next
}

func (r *wakeupNameRows) Scan(dest ...any) error {
	const firstSetterColumn = 13
	for i, value := range r.setter {
		reflect.ValueOf(dest[firstSetterColumn+i]).Elem().SetString(value)
	}
	return nil
}

func (r *wakeupNameRows) Err() error { return nil }

func TestScanWorkerWakeupRowsNamesTheSetter(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ label, agentType, want string }{
		{"wake-up set by a human", "human", "h@odea"},
		{"wake-up set by an agent", "codex", "h@m2"},
	} {
		got, err := (&WorkerRepo{}).scanWorkerWakeupRows(&wakeupNameRows{setter: []string{"h", "m2", c.agentType}})
		if err != nil || len(got) != 1 {
			t.Fatalf("%s: rows = %d, err = %v", c.label, len(got), err)
		}
		if got[0].SetByHandle != c.want {
			t.Errorf("%s: handle = %q, want %q", c.label, got[0].SetByHandle, c.want)
		}
	}
}
