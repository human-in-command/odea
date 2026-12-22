# Observability: Logs, Metrics and Health

What the server logs and measures, and what must never appear there.

- **Structured logging**: Use stdlib `log/slog` with JSON output in production and text output in local dev. Attach `request_id`, `actor_kind`, `actor_id`, and `thread_id` (when applicable) as structured attributes — never interpolate untrusted input into the log message string.
- **Log levels**: `ERROR` for a failure of the server, including a request answered with a 5xx; `WARN` for what deserves a look, including a request that lasted `httpx.SlowRequestThreshold` or more; `INFO` for events and refused requests (4xx, with their code); `DEBUG` for routine traffic, such as a request that succeeds quickly.
- **One line per request**: the middleware writes it. A handler that wants its stages in a slow line uses `httpx.NewStageTimer`, `Mark` and `Describe`, and logs nothing itself. Long-polls and streams call `httpx.DisableWriteDeadline`, which also keeps them from being reported as slow.
- **Secret redaction**: Never log tokens, hashes of short codes, bearer headers, passkey assertions, or `secret_plaintexts` content. Wrap sensitive strings in a redacted type (`RedactedString`) whose `LogValue()` returns `"[REDACTED]"`.
- **Metrics (`/metrics`)**: Expose Prometheus-compatible metrics on an internal bind address (or operator-protected endpoint):
  - HTTP request rate, latency histograms, and status classes by route pattern (never raw path with IDs, to avoid cardinality explosion).
  - `pgxpool` connection stats (`acquired`, `idle`, `wait_duration`).
  - `EventBus` publish/receive counts and subscriber lag.
  - Background worker ticks (wakeup fires, handoff timeouts, ephemeral sweeps).
- **Health endpoints**:
  - `GET /healthz`: liveness (process up).
  - `GET /readyz`: readiness (PostgreSQL ping + `EventBus`/`EphemeralStore` reachable).
