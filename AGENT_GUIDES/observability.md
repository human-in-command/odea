# Observability: Logs, Metrics and Health

What the server logs and measures, and what must never appear there.

- **Structured logging**: use `log/slog`, JSON in production and text in local dev. Attach `request_id`, `actor_kind`, `actor_id` and `thread_id` (when applicable) as structured attributes. Never interpolate untrusted input into the message string.
- **Log levels**: `ERROR` for a failure of the server, including a request answered with a 5xx. `WARN` for what deserves a look, including a request that lasts `httpx.SlowRequestThreshold` or more. `INFO` for events and refused requests (4xx, with their code). `DEBUG` for routine traffic, such as a request that succeeds quickly.
- **One line per request**: the middleware writes it. A handler that wants its stages in a slow line uses `httpx.NewStageTimer`, `Mark` and `Describe`, and logs nothing itself. Long-polls and streams call `httpx.DisableWriteDeadline`, which also keeps them from being reported as slow.
- **Secret redaction**: never log tokens, hashes of short codes, bearer headers, passkey assertions or the content of `secret_plaintexts`. Wrap sensitive strings in `RedactedString`, whose `LogValue()` returns `"[REDACTED]"`.
- **Metrics (`/metrics`)**: Prometheus-compatible, on an internal bind address or behind operator protection. Label HTTP metrics by route pattern, never by raw path with IDs, to avoid a cardinality explosion. The metrics themselves are listed in the code.
- **Health endpoints**: `GET /healthz` answers for liveness (the process is up). `GET /readyz` answers for readiness: PostgreSQL responds, and the `EventBus` and `EphemeralStore` are reachable.
