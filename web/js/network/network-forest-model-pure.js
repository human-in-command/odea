// @ts-check

/** @typedef {import('./network-forest-columns-pure.js').Life} Life */

/**
 * @typedef {object} LifeRecord
 * @property {string} started_at
 * @property {string | null} ended_at
 * @property {string | null} successor_code
 * @property {string | null} succession
 * @property {string | null} hibernated_at
 * @property {string | null} woken_at
 * @property {{ at: string, effort: string }[] | null} efforts
 */

/**
 * @param {string | null | undefined} text
 * @returns {number | null}
 */
function timeOf(text) {
  if (!text) return null;
  const t = Date.parse(text);
  return Number.isFinite(t) ? t : null;
}

/**
 * @param {any} sess an overview session
 * @param {LifeRecord | undefined} record its life in the history, when the history gives one
 * @param {{ contextOf: (code: string) => [number, number][], activityOf: (id: number) => [number, number][],
 *   lifetimeOf: (agentType: string) => number | null, worksOf: (code: string) => boolean }} readers
 * @returns {Life | null} the life of the session, or null when it has no start to place it
 */
export function lifeOf(sess, record, readers) {
  const startMs = timeOf(record ? record.started_at : sess.started_at);
  if (startMs === null) return null;
  const endMs = timeOf(record ? record.ended_at : sess.ended_at) ?? Infinity;
  const efforts = (record?.efforts || [])
    .map((e) => ({ at: /** @type {number} */ (timeOf(e.at)), effort: e.effort || null }))
    .filter((e) => Number.isFinite(e.at))
    .sort((a, b) => a.at - b.at);
  const last = efforts.length ? efforts[efforts.length - 1].at : startMs;
  return {
    code: sess.code,
    startMs,
    endMs,
    levelFrom: record ? Math.max(startMs, last) : null,
    hibernatedMs: timeOf(record?.hibernated_at),
    wokenMs: timeOf(record?.woken_at),
    successorCode: record?.successor_code || null,
    succession: record?.succession || null,
    efforts,
    context: readers.contextOf(sess.code),
    activity: readers.activityOf(sess.session_id),
    sess,
    lifetimeMin: readers.lifetimeOf(sess.agent_type),
    working: readers.worksOf(sess.code),
  };
}

/**
 * @param {any[]} sessions the overview sessions of the period
 * @param {Map<string, LifeRecord>} records the lives of the history, by session code
 * @param {Parameters<typeof lifeOf>[2]} readers
 * @returns {Life[]} the lives of the sessions that are drawn: the viewer's own, a start known
 */
export function livesOf(sessions, records, readers) {
  /** @type {Life[]} */
  const out = [];
  for (const sess of sessions) {
    if (!sess || !sess.code || sess.is_mine === false) continue;
    const life = lifeOf(sess, records.get(sess.code), readers);
    if (life) out.push(life);
  }
  return out;
}

/**
 * @param {number} nowMs
 * @param {number} first the earliest instant of the bar, in minutes before now
 * @param {number} step the geometry is built every step, in milliseconds
 * @returns {number} the start of the period the columns are cut from, rounded down to the step
 */
export function periodStartOf(nowMs, first, step) {
  return Math.floor((nowMs + first * 60000) / step) * step;
}
