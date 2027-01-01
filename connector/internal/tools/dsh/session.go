package dsh

// The session directory proves a session is durable after the connector died; the
// projection is what the adapter reads for tokens, context and model, never estimated.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type Projection struct {
	// Tokens: tokenUsage.totals (cumulative over the session). Input is the
	// uncached input; cache read is apart.
	Tokens struct {
		Input          int64 `json:"uncachedInputTokens"`
		Output         int64 `json:"outputTokens"`
		CacheRead      int64 `json:"cacheReadTokens"`
		CacheWrite     int64 `json:"cacheWriteTokens"`
		WithCacheWrite bool  `json:"-"`
	} `json:"-"`
	// Context: contextPressure — the fill level (pressureTokens) and the
	// window (contextWindow) of the model in use.
	Context int64
	Window  int64
	// Model: modelSelection.lastUsed, as `provider/model`.
	Model    string
	Provider string
}

type projectionFile struct {
	Record struct {
		Rows struct {
			TokenUsage struct {
				Val struct {
					Totals struct {
						Input      int64  `json:"uncachedInputTokens"`
						Output     int64  `json:"outputTokens"`
						CacheRead  int64  `json:"cacheReadTokens"`
						CacheWrite *int64 `json:"cacheWriteTokens"`
					} `json:"totals"`
				} `json:"val"`
			} `json:"tokenUsage"`
			ContextPressure struct {
				Val struct {
					PressureTokens int64 `json:"pressureTokens"`
					ContextWindow  int64 `json:"contextWindow"`
				} `json:"val"`
			} `json:"contextPressure"`
			ModelSelection struct {
				Val struct {
					LastUsed struct {
						Provider string `json:"provider"`
						Model    string `json:"model"`
					} `json:"lastUsed"`
				} `json:"val"`
			} `json:"modelSelection"`
		} `json:"rows"`
	} `json:"record"`
}

// A missing reading stays zero: it is declared missing, never estimated.
func ParseProjection(raw []byte) Projection {
	var p Projection
	var f projectionFile
	if json.Unmarshal(raw, &f) != nil {
		return p
	}
	rows := &f.Record.Rows
	p.Tokens.Input = rows.TokenUsage.Val.Totals.Input
	p.Tokens.Output = rows.TokenUsage.Val.Totals.Output
	p.Tokens.CacheRead = rows.TokenUsage.Val.Totals.CacheRead
	if rows.TokenUsage.Val.Totals.CacheWrite != nil {
		p.Tokens.CacheWrite = *rows.TokenUsage.Val.Totals.CacheWrite
		p.Tokens.WithCacheWrite = true
	}
	p.Context = rows.ContextPressure.Val.PressureTokens
	p.Window = rows.ContextPressure.Val.ContextWindow
	p.Provider = rows.ModelSelection.Val.LastUsed.Provider
	p.Model = rows.ModelSelection.Val.LastUsed.Model
	if p.Provider != "" && p.Model != "" {
		p.Model = p.Provider + "/" + p.Model
	}
	return p
}

func projectionFor(dshHome, id string) string {
	if dshHome == "" || id == "" {
		return ""
	}
	return filepath.Join(dshHome, "storages", "session_projcache", "sessions", encodeSegment(id)+".json")
}

func SessionDirFor(dshHome, cwd, id string) string {
	if dshHome == "" || id == "" {
		return ""
	}
	return filepath.Join(dshHome, "sessions", ProjectKey(cwd), encodeSegment(id))
}

// The session is on disk even if the turn process died: it resumes as a later turn.
func SessionDurable(dshHome, cwd, id string) bool {
	dir := SessionDirFor(dshHome, cwd, id)
	if dir == "" {
		return false
	}
	st, err := os.Stat(dir)
	return err == nil && st.IsDir()
}

// dsh's single-path-segment escaping: safe chars pass, everything else becomes `~XXXX`
// (uppercase hex, 4 digits).
func encodeSegment(raw string) string {
	if raw == "" {
		return ""
	}
	var sb strings.Builder
	for _, r := range raw {
		if r != '~' && (r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' ||
			r == '.' || r == '_' || r == '-') {
			sb.WriteRune(r)
		} else {
			_, _ = fmt.Fprintf(&sb, "~%04X", r)
		}
	}
	return sb.String()
}

// dsh's project-directory key for `cwd`, as dsh names it on disk.
func ProjectKey(cwd string) string {
	if cwd == "" {
		return "--root--"
	}
	var sb strings.Builder
	separatorRun := false
	for _, r := range cwd {
		if r == '/' || r == '\\' || r == ':' {
			if !separatorRun {
				sb.WriteByte('-')
			}
			separatorRun = true
			continue
		}
		separatorRun = false
		if r != '~' && (r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' ||
			r == '.' || r == '_' || r == '-') {
			sb.WriteRune(r)
		} else {
			_, _ = fmt.Fprintf(&sb, "~%04X", r)
		}
	}
	readable := strings.TrimLeft(sb.String(), "-")
	if readable == "" {
		readable = "root"
	}
	if len(readable) > 251 {
		readable = readable[:251]
	}
	return "--" + readable + "--"
}
