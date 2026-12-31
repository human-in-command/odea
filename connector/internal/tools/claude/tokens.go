// Sums the `message.usage` of the transcript, read incrementally: only what was added since the previous read.
// Only the counters are read, never the text.
package claude

import (
	"bytes"
	"encoding/json"
	"io"
	"os"

	"odea/connector/internal/contract"
)

const tokensBlock = 1 << 20

// Ready once the file was read to its end once: before that, the total would be partial.
type tokenCount struct {
	pos     int64
	seenSet map[string]struct{}
	tokens  contract.Tokens
	ready   bool
	// Numerator of the per-call mean: input, cache read and cache write tokens of the counted messages.
	// It covers exactly `tokens.Requests`, with the same de-duplication by message identifier.
	prompt int64
	split  bool
}

type usageLine struct {
	Type        string `json:"type"`
	IsSidechain bool   `json:"isSidechain"`
	Message     struct {
		ID    string `json:"id"`
		Model string `json:"model"`
		Usage *struct {
			Input         int64 `json:"input_tokens"`
			Output        int64 `json:"output_tokens"`
			CacheRead     int64 `json:"cache_read_input_tokens"`
			CacheCreation int64 `json:"cache_creation_input_tokens"`
			// The breakdown by retention, absent on older transcripts.
			CacheBreakdown *struct {
				Ephemeral5m int64 `json:"ephemeral_5m_input_tokens"`
				Ephemeral1h int64 `json:"ephemeral_1h_input_tokens"`
			} `json:"cache_creation"`
		} `json:"usage"`
	} `json:"message"`
}

var (
	usageMark     = []byte(`"usage"`)
	assistantMark = []byte(`"assistant"`)
)

// Claude Code writes one message on several lines with the same usage: count each message identifier once, main conversation only.
// Returns the bytes read up to the last newline: a cut line is re-read whole.
func AddTokens(b []byte, seenSet map[string]struct{}, t *contract.Tokens, prompt *int64, split *bool) int {
	read := 0
	for {
		i := bytes.IndexByte(b[read:], '\n')
		if i < 0 {
			return read
		}
		line := b[read : read+i]
		read += i + 1
		if !bytes.Contains(line, usageMark) || !bytes.Contains(line, assistantMark) {
			continue
		}
		var l usageLine
		if json.Unmarshal(line, &l) != nil || l.Type != "assistant" || l.IsSidechain {
			continue
		}
		u, id := l.Message.Usage, l.Message.ID
		if u == nil || id == "" || (l.Message.Model != "" && l.Message.Model[0] == '<') {
			continue
		}
		if _, ok := seenSet[id]; ok {
			continue
		}
		seenSet[id] = struct{}{}
		t.Input += u.Input
		t.Output += u.Output
		t.CacheRead += u.CacheRead
		t.CacheWrite += u.CacheCreation
		t.Requests++
		*prompt += u.Input + u.CacheRead + u.CacheCreation
		if b := u.CacheBreakdown; b != nil {
			t.CacheWrite5m += b.Ephemeral5m
			t.CacheWrite1h += b.Ephemeral1h
			*split = true
		}
	}
}

// A transcript shorter than before was rewritten: the count starts again from zero.
func (c *tokenCount) advance(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	if st.Size() < c.pos || c.seenSet == nil {
		*c = tokenCount{seenSet: map[string]struct{}{}}
	}
	if _, err := f.Seek(c.pos, io.SeekStart); err != nil {
		return err
	}
	buf := make([]byte, 0, tokensBlock)
	for {
		n, err := io.ReadFull(f, buf[len(buf):cap(buf)])
		buf = buf[:len(buf)+n]
		read := AddTokens(buf, c.seenSet, &c.tokens, &c.prompt, &c.split)
		c.pos += int64(read)
		rest := copy(buf, buf[read:])
		buf = buf[:rest]
		if err == io.EOF || err == io.ErrUnexpectedEOF {
			c.ready = true
			return nil
		}
		if err != nil {
			return err
		}
		if rest == cap(buf) {
			more := make([]byte, rest, 2*cap(buf))
			copy(more, buf)
			buf = more
		}
	}
}

// nil until the transcript has been read to its end once.
func (c *Claude) ReadTokens(s *contract.LocalSession) (*contract.Tokens, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	path := c.transcript(s)
	if path == "" {
		return nil, nil
	}
	l := c.reading(s)
	if l.account == nil {
		l.account = &tokenCount{}
	}
	if err := l.account.advance(path); err != nil || !l.account.ready {
		return nil, nil
	}
	t := l.account.tokens
	t.WithCacheWrite = true
	t.WithRequests = true
	t.WithCacheWriteSplit = l.account.split
	if t.Requests > 0 {
		// The mean is rounded: the server derives a minute's mean from (m2*r2 - m1*r1)/(r2 - r1), so the rounding error carries over,
		// up to (r1+r2)/(2*(r2-r1)) tokens on a minute holding few new requests of a long session. Only an exact delta from the server removes it.
		t.PromptTokensPerCall = (l.account.prompt + t.Requests/2) / t.Requests
		t.WithPromptPerCall = true
		// The exact sum, sent next to the mean: the server prefers it and
		// differences it per minute without the rounding error of the mean.
		t.PromptTokens = l.account.prompt
		t.WithPromptTotal = true
	}
	return &t, nil
}

func (c *Claude) ReadTokensCondition(s *contract.LocalSession) string {
	return c.transcriptCondition(s)
}
