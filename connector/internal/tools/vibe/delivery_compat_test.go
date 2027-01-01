package vibe

import (
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/tools/turnspine"
)

// The persisted acks of vibe.json (`to_acknowledge`) are resumed after a restart: a re-delivered id is not queued twice.
func TestDeliveryAcksAcrossRestart(t *testing.T) {
	t.Parallel()
	d := t.TempDir()
	a := &Agent{
		convs:     map[string]*conversation{},
		byJob:     map[string]*conversation{},
		fileState: filepath.Join(d, "vibe.json"),
	}
	old := `[{"key":"vibe-1766000000-1","job":"vibe-1766000000-1","folder":"/repo","to_acknowledge":["17"]}]`
	if err := os.WriteFile(a.fileState, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	a.load()
	del, err := a.OpenDelivery(&contract.LocalSession{Tool: "vibe", Key: "vibe-1766000000-1"}, contract.Signal{})
	if err != nil {
		t.Fatal(err)
	}
	q := a.deliveries.ByKey("vibe-1766000000-1").(*turnspine.Queue[*conversation])
	if err := del.Deliver("again", &contract.DeliveryMessage{ID: "17", Thread: "42"}); err != nil {
		t.Fatal(err)
	}
	if q.Pending() != 0 {
		t.Fatalf("delivered twice: %d message(s) queued", q.Pending())
	}
	if got := del.(interface{ Entered() []string }).Entered(); len(got) != 1 || got[0] != "17" {
		t.Fatalf("the ack was lost across the restart: %v", got)
	}
}
