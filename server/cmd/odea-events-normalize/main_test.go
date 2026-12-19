package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readRows(t *testing.T, path string) []messageRow {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows []messageRow
	for _, line := range strings.Split(string(data), "\n") {
		if line == "" {
			continue
		}
		var row messageRow
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatal(err)
		}
		rows = append(rows, row)
	}
	return rows
}

func TestRunNormalizesCorpusRows(t *testing.T) {
	t.Parallel()
	in := filepath.Join(t.TempDir(), "corpus.jsonl")
	out := filepath.Join(t.TempDir(), "normalized.jsonl")
	input := "" +
		`{"id":1,"event":"document","event_data":null,"content":"Document \"Spec\" deposited by api-core-gemini@host-a","caused_by":""}` + "\n" +
		`{"id":2,"event":"document","event_data":null,"content":"Some unstructured document notice","caused_by":""}` + "\n" +
		`{"id":3,"event":null,"event_data":{"foo":1},"content":"plain line","caused_by":""}` + "\n"
	if err := os.WriteFile(in, []byte(input), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(in, out); err != nil {
		t.Fatal(err)
	}
	rows := readRows(t, out)
	if len(rows) != 3 {
		t.Fatalf("got %d rows, want 3", len(rows))
	}
	if rows[0].Event != "document" {
		t.Fatalf("row 1 event = %q, want document", rows[0].Event)
	}
	data, ok := rows[0].EventData.(map[string]any)
	if !ok || data["qui"] != "api-core-gemini@host-a" || data["titre"] != "Spec" {
		t.Fatalf("row 1 data = %#v", rows[0].EventData)
	}
	if rows[1].Event != "" || rows[1].EventData != nil {
		t.Fatalf("row 2 should fall back to content only, got %#v", rows[1])
	}
	if rows[2].EventData == nil {
		t.Fatalf("row 3 should pass its raw event_data through, got %#v", rows[2])
	}
}
