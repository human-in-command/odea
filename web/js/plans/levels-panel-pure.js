// @ts-check

/**
 * @typedef {object} LevelsPanelView
 * @property {Array.<LevelsPanelAccount>} [accounts]
 * @property {Array.<LevelsPanelLevel>} [levels]
 * @property {Array.<LevelsPanelHandoff>} [handoffs]
 * @property {Array.<LevelsPanelLaunch>} [launches]
 * @property {{level?: string, provider?: string, account_id?: number}|null} [next_launch]
 */

/**
 * @typedef {object} LevelsPanelAccount
 * @property {number} id
 * @property {string} provider
 * @property {string} label
 * @property {string} billing_tier
 * @property {number|null} filling
 * @property {number|null} [trend_24h]
 * @property {Array.<number|null>} [history]
 */

/**
 * @typedef {object} LevelsPanelLevel
 * @property {number} rank
 * @property {string} reason
 * @property {{tool: string, model: string, effort: string, provider: string, rank: number, tool_account_id?: number, account_id?: number}|null} chosen
 * @property {Array.<{tool: string, model: string, effort: string, provider: string, reason: string, tool_account_id?: number, account_id?: number}>} [candidates]
 */

/**
 * @typedef {object} LevelsPanelHandoff
 * @property {string} at
 * @property {string|null} name
 * @property {string} [trigger]
 * @property {{model: string, effort: string}|null} [from]
 * @property {{model: string, effort: string}|null} [to]
 * @property {number|null} [thread_id]
 * @property {number|null} [session_id]
 */

/**
 * @typedef {object} LevelsPanelLaunch
 * @property {string} at
 * @property {string|null} name
 * @property {string|null} [level]
 * @property {boolean} [fallback]
 * @property {string|null} [model]
 * @property {string|null} [effort]
 * @property {number|null} [thread_id]
 * @property {number|null} [session_id]
 */

/**
 * @typedef {Map.<string|number, string>} NameMap
 */

import { tp } from '../i18n/i18n-pure.js';
import { briefLabel, sessionLevelInfo } from '../participants/model-pure.js';
import { canonicalAccountName } from './account-quota-pure.js';

const RE_EFFORT_SUFFIX = /-(low|medium|high|xhigh|max)$/i;

export const LIST_MAX = 8;

/** @param {string|null|undefined} model @param {string|null|undefined} effort @returns {string} */
export function modelName(model, effort) {
  let id = String(model || '').trim();
  if (!id) return '';
  id = id.slice(id.lastIndexOf('/') + 1);
  let eff = String(effort || '').trim().toLowerCase();
  const suffix = RE_EFFORT_SUFFIX.exec(id);
  if (suffix) {
    if (!eff) eff = suffix[1].toLowerCase();
    id = id.slice(0, suffix.index);
  }
  const glm = /^glm-(.+)$/i.exec(id);
  const name = glm ? `GLM ${glm[1]}` : briefLabel(id);
  return eff ? `${name} · ${eff}` : name;
}

/**
 * @param {string} provider
 * @param {string|null|undefined} label
 * @param {NameMap|null} names
 * @returns {string}
 */
export function accountName(provider, label, names) {
  const known = names ? names.get(provider) : undefined;
  return known || canonicalAccountName({ provider, label: label ?? undefined });
}

/** @param {number|string|null|undefined} level @returns {string} */
function levelLabel(level) {
  const l = level == null ? null : sessionLevelInfo(level);
  return l ? l.label : '';
}

/** @param {number|null|undefined} delta @returns {string} */
export function trendText(delta) {
  if (delta == null || !Number.isFinite(Number(delta))) return '';
  const n = Math.round(Number(delta));
  if (n === 0) return '=';
  return n > 0 ? `↗ +${n}` : `↘ −${-n}`;
}

/**
 * @param {LevelsPanelView|null|undefined} view
 * @param {string|number} id
 * @param {string|null} [provider]
 * @returns {{filling: number|null, trend: string, history: Array.<number|null>}|null}
 */
export function accountFilling(view, id, provider = null) {
  const accounts = (view && view.accounts) || [];
  const byId = typeof id === 'number' ? accounts.find((x) => x.id === id) : undefined;
  const prov = provider || (typeof id === 'string' ? id : null);
  const hasIdsForProv = prov != null && accounts.some((x) => x.provider === prov && x.id != null);
  const a = byId || (!hasIdsForProv && prov != null ? accounts.find((x) => x.provider === prov) : undefined);
  if (!a) return null;
  const history = a.history || [];
  if (history.filter((v) => v != null).length < 2) return null;
  return { filling: a.filling == null ? null : Math.round(a.filling), trend: trendText(a.trend_24h), history };
}

/**
 * Null points break the line so gaps stay gaps.
 * @param {Array.<number|null>|null} history
 * @param {number} width
 * @param {number} height
 * @returns {{line: string, area: string}}
 */
export function trendPaths(history, width, height) {
  const pts = history || [];
  const top = Math.max(100, ...pts.filter((v) => v != null));
  const x = (/** @type {number} */ i) => (pts.length > 1 ? (i * width) / (pts.length - 1) : width);
  const y = (/** @type {number} */ v) => 1.5 + (height - 3) * (1 - v / top);
  /** @type {number[][]} */
  const runs = [];
  /** @type {number[]|null} */
  let run = null;
  pts.forEach((/** @type {number|null} */ v, i) => {
    if (v == null) { run = null; return; }
    if (!run) { run = []; runs.push(run); }
    run.push(i);
  });
  const draw = (/** @type {number[]} */ r) => r.map((i, k) => `${k ? 'L' : 'M'}${x(i).toFixed(1)} ${y(/** @type {number} */ (pts[i])).toFixed(1)}`).join('');
  const drawn = runs.filter((r) => r.length > 1);
  return {
    line: drawn.map(draw).join(''),
    area: drawn.map((r) => `${draw(r)}L${x(r[r.length - 1]).toFixed(1)} ${height}L${x(r[0]).toFixed(1)} ${height}Z`).join(''),
  };
}

/** @param {{thread_id?: number|null, session_id?: number|null}} l @returns {string|null} */
function lineHref(l) {
  if (l.thread_id) return `/threads/${l.thread_id}`;
  return l.session_id ? `/sessions#s${l.session_id}` : null;
}

/**
 * @param {LevelsPanelView|null|undefined} view
 * @returns {Array.<{at: string, name: string, how: string, warn: boolean, from: string, model: string, href: string|null}>}
 */
export function handoffLines(view) {
  return ((view && view.handoffs) || []).slice(0, LIST_MAX).map((l) => {
    const from = modelName(l.from && l.from.model, l.from && l.from.effort);
    const model = modelName(l.to && l.to.model, l.to && l.to.effort) || '—';
    return {
      at: l.at,
      name: l.name || '—',
      how: l.trigger === 'auto' ? tp('levels.handoff_auto') : tp('levels.handoff_asked'),
      warn: false,
      from: from === model ? '' : from,
      model,
      href: lineHref(l),
    };
  });
}

/**
 * @param {LevelsPanelView|null|undefined} view
 * @returns {Array.<{at: string, name: string, how: string, warn: boolean, from: string, model: string, href: string|null}>}
 */
export function launchLines(view) {
  return ((view && view.launches) || []).slice(0, LIST_MAX).map((l) => {
    const level = levelLabel(l.level);
    return {
      at: l.at,
      name: l.name || '—',
      how: !level ? tp('levels.imposed')
        : l.fallback ? tp('levels.launch_fallback', { niveau: level }) : level,
      warn: !!(level && l.fallback),
      from: '',
      model: modelName(l.model, l.effort) || '—',
      href: lineHref(l),
    };
  });
}

/**
 * @typedef {'none'|'open'|'no_supervised'|'client_zdr'} ProjectKind
 */

/** @type {Array.<ProjectKind>} */
export const PROJECT_KINDS = ['none', 'open', 'no_supervised', 'client_zdr'];

export const LEVELS_PANEL_PATH = '/api/v3/ui/model-selection/panel';

/**
 * @param {ProjectKind} kind
 * @returns {string}
 */
export function levelsPanelPath(kind) {
  return kind === 'none' ? LEVELS_PANEL_PATH : `${LEVELS_PANEL_PATH}?project_marks=${kind}`;
}

/**
 * @param {ProjectKind} current
 * @param {string} key
 * @returns {ProjectKind|null}
 */
export function nextProjectKind(current, key) {
  const i = PROJECT_KINDS.indexOf(current);
  const last = PROJECT_KINDS.length - 1;
  switch (key) {
    case 'ArrowRight':
    case 'ArrowDown':
      return PROJECT_KINDS[i >= last ? 0 : i + 1];
    case 'ArrowLeft':
    case 'ArrowUp':
      return PROJECT_KINDS[i <= 0 ? last : i - 1];
    case 'Home':
      return PROJECT_KINDS[0];
    case 'End':
      return PROJECT_KINDS[last];
    default:
      return null;
  }
}
