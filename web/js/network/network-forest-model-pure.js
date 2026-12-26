// @ts-check

/** @typedef {import('./network-forest-columns-pure.js').Life} Life */
/** @typedef {import('./network-forest-columns-pure.js').EffortStep} EffortStep */

/**
 * @typedef {object} LifeRecord
 * @property {string} started_at
 * @property {string | null} ended_at
 * @property {string | null} successor_code
 * @property {string | null} succession
 * @property {string | null} hibernated_at
 * @property {string | null} woken_at
 * @property {{ at: string, effort: string, level?: string | null }[]} [efforts] the changes of effort, by time; level only once the history gives it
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
 * @param {LifeRecord | undefined} record
 * @returns {EffortStep[]} the changes of effort of the life, in time order; the unreadable ones are dropped
 */
export function effortsOf(record) {
  /** @type {EffortStep[]} */
  const out = [];
  for (const e of record?.efforts || []) {
    const atMs = timeOf(e?.at);
    if (atMs === null || typeof e.effort !== 'string' || e.effort === '') continue;
    out.push({ atMs, effort: e.effort, level: typeof e.level === 'string' && e.level !== '' ? e.level : null });
  }
  return out.sort((a, b) => a.atMs - b.atMs);
}

/**
 * @param {any} sess an overview session
 * @param {LifeRecord | undefined} record its life in the history, when the history gives one
 * @param {{ contextOf: (code: string) => [number, number][], activityOf: (code: string) => [number, number][],
 *   lifetimeOf: (agentType: string) => number | null, worksOf: (code: string) => boolean }} readers
 * @returns {Life | null} the life of the session, or null when it has no start to place it
 */
export function lifeOf(sess, record, readers) {
  const startMs = timeOf(record ? record.started_at : sess.started_at);
  if (startMs === null) return null;
  const endMs = timeOf(record ? record.ended_at : sess.ended_at) ?? Infinity;
  return {
    code: sess.code,
    startMs,
    endMs,
    hibernatedMs: timeOf(record?.hibernated_at),
    wokenMs: timeOf(record?.woken_at),
    successorCode: record?.successor_code || null,
    succession: record?.succession || null,
    efforts: effortsOf(record),
    context: readers.contextOf(sess.code),
    activity: readers.activityOf(sess.code),
    sess,
    lifetimeMin: readers.lifetimeOf(sess.agent_type),
    working: readers.worksOf(sess.code),
  };
}

/**
 * @param {any} head an overview session
 * @param {Map<string, LifeRecord>} records
 * @param {Parameters<typeof lifeOf>[2]} readers
 */
function lineageOf(head, records, readers) {
  const own = lifeOf(head, records.get(head.code), readers);
  const members = own ? [own] : [];
  for (const code of head.handoff_codes || []) {
    const record = records.get(code);
    const life = record && lifeOf({ ...head, code }, record, readers);
    if (life) members.push(life);
  }
  members.sort((a, b) => a.startMs - b.startMs);
  const codes = new Set(members.map((l) => l.code));
  members.forEach((life, i) => {
    const next = members[i + 1];
    if (next && !(life.successorCode && codes.has(life.successorCode))) life.successorCode = next.code;
  });
  return members;
}

/**
 * @param {any[]} sessions the overview sessions of the period
 * @param {Map<string, LifeRecord>} records the lives of the history, by session code
 * @param {Parameters<typeof lifeOf>[2]} readers
 * @returns {Life[]} the lives of the sessions that are drawn, their predecessors included: the viewer's own, a start known
 */
export function livesOf(sessions, records, readers) {
  const listed = new Set(sessions.map((s) => s?.code));
  /** @type {Life[]} */
  const out = [];
  for (const sess of sessions) {
    if (!sess || !sess.code || sess.is_mine === false) continue;
    const handoffs = (sess.handoff_codes || []).filter((/** @type {string} */ code) => !listed.has(code));
    out.push(...lineageOf({ ...sess, handoff_codes: handoffs }, records, readers));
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
