/*
 * Odea v2 — session-values-pure.js: what the screens do with the values a connector tick
 * pushes (`session.metrics`, `session.activity`): apply them to the sessions a view holds,
 * and say when that is not enough and the view must reread. Also: whether a change that
 * names its sessions (`scope.only`) concerns a view. Pure: no DOM, no network.
 */

// @ts-check

import { contextAlerts } from '../sessions/sessions-pure.js';

/**
 * @typedef {import('../../../tests/front/types/api.generated.js').DomainLiveSessionValue} PushedSession
 * @typedef {import('../../../tests/front/types/api.generated.js').Apiv3SessionMetricsView} Measures
 */

/**
 * A row holding a session's measures: a participant, or a card of "For You".
 * @typedef {object} HeldSession
 * @property {number|null} [session_id]
 * @property {number} [id]
 * @property {Measures|null} [metrics]
 * @property {number|null} [compaction_requested]
 */

/**
 * True when a change concerns a view that shows `ids`. A change that names no session,
 * or a view that has read nothing yet (`ids` null), is always concerned.
 * @param {{only?: number[]}|null|undefined} scope
 * @param {Set<number>|null} ids
 * @returns {boolean}
 */
export function concerns(scope, ids) {
  return !scope || !scope.only || !ids || scope.only.some((id) => ids.has(id));
}

/** @param {HeldSession} row */
const inAlert = (row) => contextAlerts([{ ...row, session_id: row.session_id ?? undefined }]).length > 0;

/**
 * The sessions "For You" shows: those any of its cards names, and among the measured ones
 * only those it flags (`context_sessions` also holds sessions it does not draw).
 * @param {Record<string, unknown>|null|undefined} data
 * @returns {Set<number>|null}
 */
export function forYouSessionIds(data) {
  if (!data) return null;
  /** @type {Set<number>} */
  const ids = new Set();
  /** @param {unknown} node */
  const walk = (node) => {
    if (Array.isArray(node)) { node.forEach(walk); return; }
    if (!node || typeof node !== 'object') return;
    for (const [key, value] of Object.entries(node)) {
      if (key === 'session_id' && typeof value === 'number') ids.add(value);
      else if (key !== 'context_sessions') walk(value);
    }
  };
  walk(data);
  const measured = /** @type {HeldSession[]} */ (data.context_sessions || []);
  for (const row of measured) {
    if (typeof row.session_id === 'number' && (inAlert(row) || row.compaction_requested != null)) {
      ids.add(row.session_id);
    }
  }
  return ids;
}

/**
 * Applies pushed values to what "For You" holds (its rows are updated in place).
 * `reread`: a session entered or left the context alerts, or a compaction request appeared
 * or went away. `asked` remembers the sessions beyond the threshold that no card holds
 * (filtered out by the spaces, beyond the list's length), so each asks for one read only.
 * @param {{context_sessions?: HeldSession[], compactions?: HeldSession[]}} data
 * @param {PushedSession[]} pushed
 * @param {Set<number>} asked
 * @returns {{reread: boolean, changed: boolean}}
 */
export function applyForYouValues(data, pushed, asked) {
  let reread = false;
  let changed = false;
  for (const value of pushed) {
    const id = value.session_id;
    const row = (data.context_sessions || []).find((x) => x.session_id === id);
    const alert = inAlert({ ...row, ...value });
    if (!alert) asked.delete(id);
    if (row) {
      if ((row.compaction_requested ?? null) !== value.compaction_requested
        || inAlert(row) !== alert) {
        reread = true;
        continue;
      }
      row.metrics = value.metrics;
      changed = true;
    } else if (alert && !asked.has(id)) {
      asked.add(id);
      reread = true;
    }
    const compaction = value.compaction_requested == null ? null
      : (data.compactions || []).find((c) => c.id === value.compaction_requested);
    if (compaction) {
      compaction.metrics = value.metrics;
      changed = true;
    }
  }
  return { reread, changed };
}

/**
 * Applies pushed values to the participants of the open thread, in place. Returns those
 * whose gauge must be redrawn; a session no participant holds changes nothing.
 * @param {HeldSession[]} participants
 * @param {PushedSession[]} pushed
 * @returns {HeldSession[]}
 */
export function applyThreadValues(participants, pushed) {
  const changed = [];
  for (const value of pushed) {
    for (const p of participants) {
      if (p.session_id !== value.session_id) continue;
      p.metrics = value.metrics;
      changed.push(p);
    }
  }
  return changed;
}
