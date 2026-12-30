package operations

import (
	"strconv"
	"strings"

	"odea/shared/apiv3"
)

// search (search): the memory search of the server, one line per result —
// when, what kind, the thread, the author, an excerpt, the command that opens
// it — then the cursor of the next page. A refusal comes back as the server
// wrote it: why, and what to do.
func (g *Operations) search(a A, _ *string) (Output, error) {
	var words []string
	for _, w := range a.List("words") {
		if s, ok := w.Str(); ok {
			words = append(words, s)
		}
	}
	params := []Param{{"q", strings.Join(words, " ")}}
	if in := a.String("in"); in != "" {
		params = append(params, Param{"in", in})
	}
	if n, ok := a.Int64("thread"); ok {
		params = append(params, Param{"thread", strconv.FormatInt(n, 10)})
	}
	if p := a.String("project"); p != "" {
		params = append(params, Param{"project", p})
	}
	if c := a.String("before"); c != "" {
		params = append(params, Param{"before", c})
	}
	if n, ok := a.Int64("count"); ok {
		params = append(params, Param{"limit", strconv.FormatInt(n, 10)})
	}
	r, raw, err := answered[apiv3.MemorySearchResponse](g, "GET", apiv3.MemorySearchPath+Q(params...), nil)
	if err != nil {
		return Output{}, err
	}
	var lines []string
	for _, res := range r.Results {
		l := g.hm(res.At) + " " + string(res.Kind) + " " +
			threadRef(strconv.FormatInt(res.ThreadID, 10), res.ThreadSubject)
		if res.Author != "" {
			l += " · " + res.Author
		}
		l += " · " + res.Excerpt
		// An automatic answer says so in the line, even when a long question
		// cuts the excerpt before the wording; the excerpt already showing it
		// is not repeated.
		if res.Automatic && !strings.Contains(res.Excerpt, automaticMark) {
			l += " · " + automaticMark
		}
		l += " → " + res.Open
		lines = append(lines, l)
	}
	// An open thread the session has not joined: the number of matches and
	// the command that joins it, never an excerpt (#1656).
	for _, j := range r.Joinable {
		lines = append(lines, "joinable "+threadRef(strconv.FormatInt(j.ThreadID, 10), j.Subject)+
			" · "+matchCount(j.Matches)+" to read once joined → "+j.Join)
	}
	if len(lines) == 0 {
		lines = append(lines, "no result")
	}
	if r.Next != "" {
		lines = append(lines, "next page: --before "+r.Next)
	}
	return Output{Text: attached(lines), Raw: raw}, nil
}

// automaticMark is the wording of an automatic answer, as the server writes it
// (domain.AutomaticAnswerText). The connector cannot import the server's
// domain, so the wording is kept here, and the test pins it.
const automaticMark = "Automatic answer (sent by Odea, not typed by the human)"

// matchCount writes a number of results, singular for one.
func matchCount(n int) string {
	if n == 1 {
		return "1 result"
	}
	return strconv.Itoa(n) + " results"
}

// recall (recall): the recall text of a thread as the server serves it.
func (g *Operations) recall(a A, _ *string) (Output, error) {
	r, raw, err := answered[apiv3.MemoryRecallResponse](g, "GET", "/api/v3/threads/"+a.String("thread")+"/recall", nil)
	if err != nil {
		return Output{}, err
	}
	t := r.Text
	if t == "" {
		t = "no recall"
	}
	return Output{Text: t, Raw: raw}, nil
}
