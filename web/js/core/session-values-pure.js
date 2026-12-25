// @ts-check

import { contextAlerts } from '../sessions/sessions-pure.js';

/**
 * @typedef {import('../../../tests/front/types/api.generated.js').DomainLiveSessionValue} PushedSession
 * @typedef {import('../../../tests/front/types/api.generated.js').Apiv3SessionMetricsView} Measures
 */

/**
 * @typedef {object} HeldSession
 * @property {number|null} [session_id]
 * @property {number} [id]
 * @property {Measures|null} [metrics]
 * @property {number|null} [compaction_requested]
 */

/**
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
