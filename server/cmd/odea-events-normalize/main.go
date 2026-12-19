// Command odea-events-normalize applies the legacy system-event
// normaliser to a corpus of raw thread-event rows (JSONL: id, event,
// event_data, content, caused_by) and writes the message shape the web
// renderer consumes (JSONL: id, kind, event, event_data, content). It
// mirrors the messages endpoint: a row whose event is unknown or
// incomplete keeps only its server text, exactly as the endpoint would
// serve it, so tools/events_corpus.py can render the same corpus before
// and after a change and diff the displayed strings.
package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"strings"

	"odea/server/internal/adapters/httpapi"
)

type corpusRow struct {
	ID        int64           `json:"id"`
	Event     *string         `json:"event"`
	EventData json.RawMessage `json:"event_data"`
	Content   string          `json:"content"`
	CausedBy  string          `json:"caused_by"`
}

type messageRow struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Event     string `json:"event,omitempty"`
	EventData any    `json:"event_data,omitempty"`
	Content   string `json:"content"`
}

func main() {
	in := flag.String("in", "", "corpus JSONL to read (required)")
	out := flag.String("out", "", "normalised JSONL to write (required)")
	flag.Parse()
	if *in == "" || *out == "" {
		fmt.Fprintln(os.Stderr, "odea-events-normalize: -in and -out are required")
		os.Exit(2)
	}
	if err := run(*in, *out); err != nil {
		fmt.Fprintln(os.Stderr, "odea-events-normalize:", err)
		os.Exit(1)
	}
}

func run(inPath, outPath string) error {
	in, err := os.Open(inPath)
	if err != nil {
		return fmt.Errorf("open corpus: %w", err)
	}
	defer in.Close()
	out, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create output: %w", err)
	}
	defer out.Close()
	enc := json.NewEncoder(out)
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var row corpusRow
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			return fmt.Errorf("parse corpus row: %w", err)
		}
		norm, err := normalizeRow(row)
		if err != nil {
			return fmt.Errorf("normalise row %d: %w", row.ID, err)
		}
		if err := enc.Encode(norm); err != nil {
			return fmt.Errorf("write normalised row: %w", err)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read corpus: %w", err)
	}
	return nil
}

func normalizeRow(row corpusRow) (messageRow, error) {
	out := messageRow{ID: row.ID, Kind: "system", Content: row.Content}
	var raw any
	if len(row.EventData) > 0 {
		if err := json.Unmarshal(row.EventData, &raw); err != nil {
			return out, fmt.Errorf("invalid event_data: %w", err)
		}
	}
	if row.Event == nil || strings.TrimSpace(*row.Event) == "" {
		out.EventData = raw
		return out, nil
	}
	event, data := httpapi.NormalizeSystemEventForCorpus(*row.Event, raw, row.Content, row.CausedBy)
	if event == "" {
		return out, nil
	}
	out.Event = event
	if data != nil {
		out.EventData = data
	}
	return out, nil
}
