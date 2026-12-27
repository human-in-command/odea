// @ts-check

/** @typedef {import('../../../tests/front/types/api.generated.js').SessionUiSessionItem} SessionItem */
/** @typedef {import('../../../tests/front/types/api.generated.js').Apiv3SessionMetricsView} MetricsView */

// Extra fields beyond generated API types (e.g. value_stale, stale, successor) are absent
// on the wire today; kept so screen behavior does not change.
/**
 * @typedef {MetricsView & {in_turn?: boolean|null, value_stale?: boolean, stale?: boolean}} SessionMetrics
 */

/**
 * @typedef {import('../../../tests/front/types/api.generated.js').SessionUiSessionHandoff & {
 *   successor?: {name?: string, ended_at?: string|null}|null, triggered_context?: number|null, triggered_threshold?: number|null}} SessionHandoff
 */

/**
 * @typedef {import('../../../tests/front/types/api.generated.js').SessionUiSessionTakeoverOf & {trigger?: string}} SessionTakeover
 */

/**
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
