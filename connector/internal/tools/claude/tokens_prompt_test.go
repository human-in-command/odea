package claude

import (
	"os"
	"path/filepath"
	"testing"

	"odea/connector/internal/contract"
	"odea/connector/internal/machine"
)

func usageJSON(id string, in, cr, cc, w5, w1 int64, breakdown bool) string {
	b := ""
	if breakdown {
		b = `,"cache_creation":{"ephemeral_5m_input_tokens":` + itoa(w5) + `,"ephemeral_1h_input_tokens":` + itoa(w1) + `}`
	}
	return `{"type":"assistant","message":{"id":"` + id + `","model":"claude-x","usage":{"input_tokens":` + itoa(in) +
		`,"output_tokens":1,"cache_read_input_tokens":` + itoa(cr) + `,"cache_creation_input_tokens":` + itoa(cc) + b + `}}}` + "\n"
}

func itoa(n int64) string {
	if n == 0 {
		return "0"
	}
	var d []byte
	for ; n > 0; n /= 10 {
		d = append([]byte{byte('0' + n%10)}, d...)
	}
	return string(d)
}

func TestAddTokensSplitOnlyWhenObserved(t *testing.T) {
	var tk contract.Tokens
	var prompt int64
	var split bool
	seen := map[string]struct{}{}
	AddTokens([]byte(usageJSON("a", 1, 2, 3, 0, 0, false)), seen, &tk, &prompt, &split)
	if split || tk.CacheWrite5m != 0 || tk.CacheWrite1h != 0 || prompt != 6 {
		t.Fatalf("sans détail : split=%v %+v prompt=%d", split, tk, prompt)
	}
	AddTokens([]byte(usageJSON("b", 10, 20, 30, 10, 20, true)), seen, &tk, &prompt, &split)
	if !split || tk.CacheWrite5m != 10 || tk.CacheWrite1h != 20 || prompt != 66 {
		t.Fatalf("avec détail : split=%v %+v prompt=%d", split, tk, prompt)
	}
}

// Two successive pushes: the mean recovered by the server formula
// (mean x requests, difference, divided by the requests delta) is the mean of
// exactly the requests added between the pushes.
func TestReadTokensPromptMeanRecoverableByServer(t *testing.T) {
	dir := t.TempDir()
	proj := filepath.Join(dir, "projects", "p1")
	if err := os.MkdirAll(proj, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(proj, "k1.jsonl")
	write := func(s string) {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if _, err := f.WriteString(s); err != nil {
			t.Fatal(err)
		}
	}
	c := New(machine.LocalePath(), nil, nil)
	c.root = dir
	s := &contract.LocalSession{Tool: Tool, Key: "k1"}

	// First push: prompts 1000 and 3000 (a duplicated line must not count).
	write(usageJSON("a", 100, 800, 100, 100, 0, true) + usageJSON("a", 100, 800, 100, 100, 0, true) + usageJSON("b", 200, 2500, 300, 0, 300, true))
	p1, err := c.ReadTokens(s)
	if err != nil || p1 == nil {
		t.Fatalf("%v %+v", err, p1)
	}
	// Second push: three more requests, prompts 5000, 6000, 7000.
	write(usageJSON("c", 500, 4000, 500, 500, 0, true) + usageJSON("d", 600, 5000, 400, 0, 400, true) + usageJSON("e", 700, 6000, 300, 300, 0, true))
	p2, err := c.ReadTokens(s)
	if err != nil || p2 == nil {
		t.Fatalf("%v %+v", err, p2)
	}
	if p1.Requests != 2 || p2.Requests != 5 || !p2.WithPromptPerCall || !p2.WithCacheWriteSplit {
		t.Fatalf("%+v %+v", p1, p2)
	}
	if p1.PromptTokensPerCall != 2000 {
		t.Fatalf("première moyenne : %d", p1.PromptTokensPerCall)
	}
	// The server's formula (computePromptPerCallDelta).
	delta := p2.Requests - p1.Requests
	got := (p2.PromptTokensPerCall*p2.Requests - p1.PromptTokensPerCall*p1.Requests) / delta
	if got != 6000 {
		t.Fatalf("moyenne récupérée %d, attendu 6000", got)
	}
	// The exact cumulative sum, not the rounded mean times requests.
	if !p1.WithPromptTotal || p1.PromptTokens != 4000 || !p2.WithPromptTotal || p2.PromptTokens != 22000 {
		t.Fatalf("exact prompt sums: %d %d", p1.PromptTokens, p2.PromptTokens)
	}
	if p2.CacheWrite5m != 900 || p2.CacheWrite1h != 700 {
		t.Fatalf("répartition : %+v", p2)
	}
}
