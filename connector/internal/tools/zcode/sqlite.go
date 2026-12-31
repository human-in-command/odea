package zcode

// Read-only access to ZCode's database via pure Go SQLite (modernc.org/sqlite): no cgo,
// so cross-compilation holds.

import (
	"database/sql"
	"fmt"
	"math"
	"net/url"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"odea/connector/internal/contract"
)

// Drive paths become /C:/... and a UNC \\host\share puts the host as authority: SQLite
// refuses file://C:%5C... ("invalid uri authority"), which url.URL renders alone.
func baseURI(osName, base string) string {
	if osName != "windows" {
		return (&url.URL{Scheme: "file", Path: base}).String()
	}
	base = strings.ReplaceAll(base, `\`, "/")
	if strings.HasPrefix(base, "//") {
		if host, rest, ok := strings.Cut(strings.TrimPrefix(base, "//"), "/"); ok {
			return (&url.URL{Scheme: "file", Host: host, Path: "/" + rest}).String()
		}
	}
	if len(base) > 1 && base[1] == ':' {
		base = "/" + base
	}
	return (&url.URL{Scheme: "file", Path: base}).String()
}

func dsn(base string, timeout time.Duration) string {
	return baseURI(runtime.GOOS, base) + "?mode=ro&_pragma=busy_timeout(" + strconv.Itoa(int(timeout.Milliseconds())) + ")"
}

// Fallback: immutable=1 reads the consolidated data without the WAL, with no lock and no
// busy_timeout. mode=ro too: without it the driver would create an absent database.
func dsnImmutable(base string) string {
	return baseURI(runtime.GOOS, base) + "?mode=ro&immutable=1"
}

// Busy means a live turn is writing: retried a few times.
func line(base string, trials int, pause, timeout time.Duration, query string, args ...any) []any {
	for i := 0; i < trials; i++ {
		r, err := lineOnce(base, timeout, query, args...)
		if err == nil {
			return r
		}
		if err == sql.ErrNoRows {
			return nil
		}
		time.Sleep(pause)
	}
	return nil
}

func lineOnce(base string, timeout time.Duration, query string, args ...any) ([]any, error) {
	db, err := sql.Open("sqlite", dsn(base, timeout))
	if err != nil {
		return nil, err
	}
	defer db.Close()
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}
		return nil, sql.ErrNoRows
	}
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	values := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range values {
		ptrs[i] = &values[i]
	}
	if err := rows.Scan(ptrs...); err != nil {
		return nil, err
	}
	return values, nil
}

func text(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case []byte:
		return string(x), true
	}
	return "", false
}

func integer(v any) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case float64:
		return int64(x), true
	case string:
		n, err := strconv.ParseInt(x, 10, 64)
		return n, err == nil
	case []byte:
		n, err := strconv.ParseInt(string(x), 10, 64)
		return n, err == nil
	}
	return 0, false
}

// A read failure goes up with its exact error (logged, throttled), not as a silent nil;
// immutable=1 is then tried, reading the consolidated data without the WAL.
func ReadMetric(base, sessionID string) (*Metric, string) {
	dRo := dsn(base, time.Second)
	m, err := readMetric(dRo, sessionID)
	if err == nil {
		return m, ""
	}
	if sayMetric(base, sessionID, "lecture", err.Error()) {
		metricJournal("measure %s: mode=ro read failed (%s): %v — trying immutable=1", sessionID, dRo, err)
	}
	dImm := dsnImmutable(base)
	m, err = readMetric(dImm, sessionID)
	if err == nil {
		if sayMetric(base, sessionID, "repli", "consolide") {
			metricJournal("measure %s: immutable=1 fallback — reading consolidated DB without WAL", sessionID)
		}
		return m, ""
	}
	if sayMetric(base, sessionID, "repli", err.Error()) {
		metricJournal("measure %s: immutable=1 fallback also failed (%s): %v — metric silent", sessionID, dImm, err)
	}
	return nil, err.Error()
}

var openBase = func(uri string) (*sql.DB, error) {
	return sql.Open("sqlite", uri)
}

func readMetric(uri, sessionID string) (*Metric, error) {
	db, err := openBase(uri)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	out := &Metric{}
	nothing := true
	var model, entry, start, variant any
	err = db.QueryRow("SELECT model_id, input_tokens, started_at, variant FROM model_usage "+
		"WHERE session_id = ? AND query_source = 'main_turn' AND status = 'completed' "+
		"ORDER BY started_at DESC LIMIT 1", sessionID).Scan(&model, &entry, &start, &variant)
	if err != nil && err != sql.ErrNoRows {
		return nil, err
	}
	if err == nil {
		if modelStr, ok := text(model); ok && modelStr != "" {
			out.Model = modelStr
			if ctx, ok := integer(entry); ok && ctx != 0 {
				out.Context = ctx
			}
			out.WithContext = true
			nothing = false
			if v, ok := text(variant); ok {
				out.Reasoning = v
			}
			if n, ok := integer(start); ok && n > 0 {
				out.At = ISODate(intToInstant(n))
			}
		}
	}
	// the turn state from the last message, more than from turn_usage.
	d, err := readLast(db, sessionID)
	if err != nil {
		return nil, err
	}
	if d.WithMessage {
		var known bool
		out.Activity, out.InTurn, known = ActivityOf(d, time.Now())
		out.WithActivity, out.WithTr = known, known
		nothing = false
	}
	if t, err := readTokens(db, sessionID); err != nil {
		return nil, err
	} else if t != nil {
		out.Tokens = t
		nothing = false
	}
	if nothing {
		return nil, nil
	}
	return out, nil
}

// The measurement has no injected log outside the connector: it writes to stderr, which
// on Windows is redirected to odea.log at start.
func metricJournal(format string, a ...any) {
	fmt.Fprintln(os.Stderr, time.Now().Format("2006-01-02T15:04:05")+
		" odea-connector: zcode: "+fmt.Sprintf(format, a...))
}

// One line per session and per change of error: the measurement comes back every few
// seconds.
var lastMetricError sync.Map

func sayMetric(base, session, what, line string) bool {
	keyName := what + "\x00" + base + "\x00" + session
	if said, ok := lastMetricError.Load(keyName); ok && said == line {
		return false
	}
	lastMetricError.Store(keyName, line)
	return true
}

// Reads through the index (session, time_created): never a table scan.
func readLast(db *sql.DB, sessionID string) (Last, error) {
	var d Last
	var role, end, finished, created, modified any
	err := db.QueryRow("SELECT time_created, time_updated, json_extract(data, '$.role'), "+
		"json_extract(data, '$.finish'), json_extract(data, '$.time.completed') FROM message "+
		"WHERE session_id = ? ORDER BY time_created DESC LIMIT 1", sessionID).
		Scan(&created, &modified, &role, &end, &finished)
	if err == sql.ErrNoRows {
		return d, nil
	}
	if err != nil {
		return d, err
	}
	d.WithMessage = true
	d.Role, _ = text(role)
	d.Finish, _ = text(end)
	d.Created, _ = integer(created)
	d.Modified, _ = integer(modified)
	d.Terminated, _ = integer(finished)
	var turnEnded any
	if err := db.QueryRow("SELECT max(completed_at) FROM turn_usage WHERE session_id = ?", sessionID).
		Scan(&turnEnded); err != nil {
		return d, err
	}
	d.LastTurnEnd, _ = integer(turnEnded)
	if d.LastTurnEnd >= d.Created && d.LastTurnEnd > 0 {
		return d, nil
	}
	var start any
	if err := db.QueryRow("SELECT max(time_created) FROM (SELECT time_created, data FROM message "+
		"WHERE session_id = ? ORDER BY time_created DESC LIMIT 200) "+
		"WHERE json_extract(data, '$.role') = 'user'", sessionID).Scan(&start); err != nil {
		return d, err
	}
	d.TurnStart, _ = integer(start)
	return d, nil
}

// input_tokens includes the cache: the input excluding cache is derived from it.
func readTokens(db *sql.DB, sessionID string) (*contract.Tokens, error) {
	var n, entry, output, read, written any
	err := db.QueryRow("SELECT count(*), "+
		"sum(max(0, coalesce(input_tokens, 0) - coalesce(cache_read_input_tokens, 0) - coalesce(cache_creation_input_tokens, 0))), "+
		"sum(coalesce(output_tokens, 0)), sum(coalesce(cache_read_input_tokens, 0)), "+
		"sum(coalesce(cache_creation_input_tokens, 0)) FROM model_usage WHERE session_id = ?", sessionID).
		Scan(&n, &entry, &output, &read, &written)
	if err != nil {
		return nil, err
	}
	t := &contract.Tokens{WithCacheWrite: true, WithRequests: true}
	t.Requests, _ = integer(n)
	if t.Requests == 0 {
		return nil, nil
	}
	t.Input, _ = integer(entry)
	t.Output, _ = integer(output)
	t.CacheRead, _ = integer(read)
	t.CacheWrite, _ = integer(written)
	return t, nil
}

// Seconds before 2001 are read too: the oldest form in the database.
func intToInstant(n int64) time.Time {
	if n < 1e12 {
		return time.Unix(n, 0)
	}
	return time.UnixMilli(n)
}

func ISODate(t time.Time) string {
	return t.UTC().Format("2006-01-02T15:04:05.000000Z")
}

func Verdict(now, lastSign, deadAfterS float64, watch, inMemory bool, timeUpdatedMs float64) (bool, string) {
	if watch {
		return true, "watch active"
	}
	if inMemory {
		return true, "conversation in memory"
	}
	last := lastSign
	if timeUpdatedMs != 0 && timeUpdatedMs/1000.0 > last {
		last = timeUpdatedMs / 1000.0
	}
	age := now - last
	minutes := int64(math.Floor(age / 60))
	if age < deadAfterS {
		return true, fmt.Sprintf("sign of life %d min ago", minutes)
	}
	return false, fmt.Sprintf("ZCode conversation without sign of life for %d min "+
		"(no watch, not in memory, no activity, no incoming message)", minutes)
}
