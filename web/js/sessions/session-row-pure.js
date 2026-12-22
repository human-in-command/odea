// @ts-check
/*
 * Odea v2 — session-row-pure.js: the type of one row of the Sessions view.
 *
 * Typedefs only. The row is the generated GET /api/v3/ui/sessions item; the fields the screens
 * read beyond it are declared here, each with what the server sends today. The extras the
 * screens read but the list does not send stay unset on the wire: they are kept, not removed,
 * so that behaviour does not change, and they are named as such.
 *
 * Native ES module, no build tool.
 */

/** @typedef {import('../../../tests/front/types/api.generated.js').SessionUiSessionItem} SessionItem */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3SessionMetricsView} MetricsView */

/**
 * The live context gauge of a row. `in_turn` is set on the measured variant only. `value_stale`
 * is not sent by the server today, so the gauge's stale branch never shows on the wire.
 * `stale` is read by the Network tags; the list does not send it (dead on the wire, like `value_stale`).
 * @typedef {MetricsView & {in_turn?: boolean|null, value_stale?: boolean, stale?: boolean}} SessionMetrics
 */

/**
 * The handoff of a row as GET /api/v3/ui/sessions sends it (id, state, has_note, trigger, reason).
 * `successor`, `triggered_context` and `triggered_threshold` are read by the handoff strips but not
 * sent by the list today.
 * @typedef {import('../../../tests/front/types/api.generated.js').SessionUiSessionHandoff & {
 *   successor?: {name?: string}|null, triggered_context?: number|null, triggered_threshold?: number|null}} SessionHandoff
 */

/**
 * The takeover of a row (the session it took over). `trigger` is read by the strips but not sent today.
 * @typedef {import('../../../tests/front/types/api.generated.js').SessionUiSessionTakeoverOf & {trigger?: string}} SessionTakeover
 */

/**
 * A row of the Sessions view: the GET /api/v3/ui/sessions item, with the fields the screens read
 * on top of it. `waiting` takes the wording a wait can have (the list sends a boolean, never set
 * today); `origin` is the optional action of its launch, which the list does not send today.
 * @typedef {Omit<SessionItem, 'waiting' | 'origin' | 'metrics' | 'handoff' | 'takeover_of'> & {
 *   waiting: boolean | string | null,
 *   origin: {agora: boolean, action_id?: number|null, requester?: string} | null,
 *   metrics: SessionMetrics | null,
 *   handoff: SessionHandoff | null,
 *   takeover_of: SessionTakeover | null,
 *   state?: string,
 *   display_name?: string|null,
 *   agent_type?: string,
 *   last_activity?: {source?: string, at?: string|null}|null,
 *   no_open_thread?: boolean,
 *   relais?: unknown
 * }} SessionLine
 */

export {};
