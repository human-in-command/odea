// @ts-check

import { tp } from '../i18n/i18n-pure.js';
import { prevails } from '../plans/plan-metering.js';
import { quotaGaugeClass } from '../plans/account-quota-pure.js';

/**
 * @typedef {{machines?: {machine?: string, state?: string, tools?: string[] | null}[] | null,
 *   quotas?: (Omit<QuotaWindow, 'used' | 'limit'> & {used?: number | null, limit?: number | null})[] | null}} QuotaAccount
 */
/** @typedef {import('../../../tests/front/types/api.js').QuotaWindow} QuotaWindow */

// Language can change after loading, so this is a function.
export const deprecatedMark = () => tp('machines.deprecated');

/** @param {string | null | undefined} name @param {boolean | null | undefined} deprecated @returns {string} */
export function toolLabel(name, deprecated) {
  const n = name || '—';
  return deprecated ? tp('machines.tool_deprecated', { nom: n }) : n;
}

/** @param {Array<string | null | undefined> | null | undefined} seenOnes @param {Array<{tool?: string} | null | undefined> | null | undefined} referenceList @returns {string[]} */
export function toolOrder(seenOnes, referenceList) {
  const rank = new Map();
  for (const o of referenceList || []) {
    const id = o && o.tool;
    if (id && !rank.has(id)) rank.set(id, rank.size);
  }
  const view = [];
  const seen = new Set();
  for (const id of seenOnes || []) {
    if (!id || seen.has(id)) continue;
    seen.add(id);
    view.push(id);
  }
  const knownList = view.filter((id) => rank.has(id)).sort((a, b) => rank.get(a) - rank.get(b));
  return [...knownList, ...view.filter((id) => !rank.has(id))];
}

/**
 * @param {string[] | null | undefined} tools
 * @param {{garder?: string | null, deprecies?: Iterable<string> | null, interdits?: Iterable<string> | null}} [opts]
 * @returns {string | null}
 */
export function defaultToolChoice(tools, opts) {
  const o = opts || {};
  /** @param {Iterable<string> | null | undefined} x */
  const set = (x) => (x instanceof Set ? x : new Set(x || []));
  const dep = set(o.deprecies);
  const off = set(o.interdits);
  const list = tools || [];
  /** @param {string} id */
  const allowed = (id) => !off.has(id);
  if (o.garder && list.includes(o.garder) && allowed(o.garder)) return o.garder;
  return list.find((id) => allowed(id) && !dep.has(id)) || list.find(allowed) || null;
}

/** @param {string[] | null | undefined} main @param {string[] | null | undefined} extra @returns {string[]} */
export function mergeToolOrder(main, extra) {
  const more = extra || [];
  /** @type {string[]} */
  const out = [];
  const seen = new Set();
  for (const id of main || []) {
    if (!id || seen.has(id)) continue;
    seen.add(id);
    out.push(id);
  }
  /** @returns {Map<string, number>} */
  /** @returns {Map<string, number>} */
  const place = () => new Map(out.map((id, i) => [id, i]));
  let ou = place();
  for (const id of extra || []) {
    if (!id || ou.has(id)) continue;
    let before = -1;
    for (const neighbor of more) {
      if (neighbor === id) break;
      if (ou.has(neighbor)) before = Number(ou.get(neighbor));
    }
    out.splice(before + 1, 0, id);
    ou = place();
  }
  return out;
}

/**
 * @param {Array<{tool?: string} | null | undefined> | null | undefined} installations
 * @param {Array<{tool?: string} | null | undefined> | null | undefined} inventory
 * @param {Array<{tool?: string} | null | undefined> | null | undefined} sessions
 * @returns {string[]}
 */
export function toolsInOrder(installations, inventory, sessions) {
  /** @param {Array<{tool?: string} | null | undefined> | null | undefined} xs @returns {string[]} */
  const ids = (xs) => (xs || []).flatMap((o) => (o && o.tool ? [o.tool] : []));
  const fading = mergeToolOrder(ids(installations), ids(inventory));
  const seen = new Set(fading);
  for (const id of ids(sessions)) {
    if (!seen.has(id)) { fading.push(id); seen.add(id); }
  }
  return fading;
}

/**
 * @param {QuotaAccount[] | null | undefined} accounts
 * @param {string} tool
 * @param {string} [machineName]
 * @returns {{texte: string, niveau: string} | null}
 */
export function toolQuota(accounts, tool, machineName = '') {
  if (!tool || !Array.isArray(accounts)) return null;
  const cands = accounts.filter((c) => (c.machines || []).some((p) => p.state !== 'excluded'
    && (p.tools || []).includes(tool) && (!machineName || p.machine === machineName)));
  const cs = cands.length ? cands
    : accounts.filter((c) => (c.machines || []).some((p) => p.state !== 'excluded' && (p.tools || []).includes(tool)));
  if (!cs.length) return null;
  // used and limit are not read here: launch listing does not serve them.
  const qs = /** @type {QuotaWindow[]} */ (cs.flatMap((c) => c.quotas || []).filter((q) => q && q.unit !== 'amount'
    && q.utilization != null && Number.isFinite(Number(q.utilization))));
  if (!qs.length) return null;
  /** @type {Record<string, string>} */
  const windowName = { '5h': '5\u00a0h', week: tp('machines.week_short'), cycle: tp('machines.month') };
  const order = ['5h', 'week', 'cycle'];
  /** @type {Map<string, QuotaWindow>} */
  const byWindow = new Map();
  for (const q of qs) {
    const key = q.window || '';
    const cur = byWindow.get(key) || null;
    if (prevails(q, cur)) byWindow.set(key, q);
  }
  const retainedOnes = order.flatMap((f) => byWindow.get(f) || []);
  if (!retainedOnes.length) retainedOnes.push(qs[0]);
  /** @param {QuotaWindow} q */
  const maxPct = Math.max(...retainedOnes.map((q) => Number(q.utilization)));
  const tier = quotaGaugeClass(maxPct);
  /** @param {unknown} n */
  const fmt = (n) => Math.round(Number(n) * 10) / 10;
  const text = retainedOnes.map((q) => `${windowName[q.window || ''] || q.window} ${fmt(q.utilization)}\u00a0%`).join(' · ');
  return { texte: text, niveau: tier };
}

/**
 * @param {{credentialMissing?: boolean, etat?: string}|null|undefined} item
 * @returns {{notConnected: boolean, labelKey: string, hintKey: string}|null}
 */
export function toolConnectionStatus(item) {
  const st = item && item.etat;
  if (!item || item.credentialMissing !== true || st === 'absent' || st === 'removed') return null;
  return {
    notConnected: true,
    labelKey: 'machines.tool_not_connected',
    hintKey: 'machines.tool_connect_hint',
  };
}
