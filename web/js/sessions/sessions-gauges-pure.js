// @ts-check

/**
 * @typedef {import('./session-row-pure.js').SessionMetrics} SessionMetrics
 */

/**
 * @typedef {import('./session-row-pure.js').SessionLine} SessionLine
 */

/** @typedef {import('./warm-hibernate-pure.js').HibernationProbe} HibernationProbe */

/**
 * @typedef {HibernationProbe & {session_id?: number, metrics?: SessionMetrics|null, compaction_requested?: unknown}} ContextRow
 */

/**
 * @typedef {object} GaugeView
 * @property {string} nom
 * @property {string} texte
 * @property {string} niveau
 * @property {number} part
 * @property {string} titre
 */

import { tp } from '../i18n/i18n-pure.js';
import { decimalMark } from '../core/formats-pure.js';
import { isHibernatedSession } from './warm-hibernate-pure.js';

export const GAUGE_THRESHOLD = Object.freeze({ haut: 85, moyen: 50 });

// 85 itself does not trigger an alert ("beyond 85%").
export const ALERT_THRESHOLD = GAUGE_THRESHOLD.haut;

/** @param {number|null|undefined} p @returns {string} */
export function ringLevel(p) {
  if (p == null || !Number.isFinite(Number(p))) return 'inconnu';
  return p > ALERT_THRESHOLD ? 'haut' : p >= GAUGE_THRESHOLD.moyen ? 'moyen' : 'bas';
}

/** @param {number|null|undefined} n @returns {string|null} */
export function maxText(n) {
  const v = Number(n);
  if (!Number.isFinite(v) || v <= 0) return null;
  if (v >= 1e6) return decimalMark(`${Math.round(v / 1e5) / 10} M`);
  return `${Math.round(v / 1e3)} k`;
}

/** @param {SessionMetrics|null|undefined} m @returns {string|null} */
export function measureState(m) {
  if (!m) return null;
  if (m.state === 'failed') return 'echec';
  if (m.context_used == null) return 'non_mesuree';
  if (m.nature === 'cumulative') return 'cumul';
  if (m.value_stale) return 'perimee';
  if (m.percent == null) return m.context_max == null ? 'sans_fenetre' : 'depasse';
  return 'mesuree';
}

/** @param {SessionMetrics|null} m @returns {string} */
export function contextText(m) {
  const e = measureState(m);
  // `m` is non-null past this line: measureState answers null only for a missing `m`.
  if (e == null || e === 'non_mesuree') return '—';
  if (e === 'echec') return tp('ss.ctx_fail');
  if (e === 'cumul') return tp('ss.ctx_unmeasurable');
  if (e === 'sans_fenetre' || e === 'depasse') return maxText(m?.context_used) ?? String(m?.context_used);
  return `${m?.percent} %`;
}

/** @param {SessionMetrics|null} m @returns {string} */
export function contextTitle(m) {
  if (!m) return '';
  const l = [];
  if (m.state === 'failed') l.push(tp('ss.ctx_fail_reason', { raison: m.reason || tp('ss.ctx_unknown_reason') }));
  if (m.nature === 'cumulative') {
    l.push(tp('ss.ctx_cumul_tip'));
  }
  if (m.context_used != null && m.context_max != null && m.nature !== 'cumulative') {
    l.push(tp('ss.ctx_pct_of', { p: m.percent, max: maxText(m.context_max) }));
  }
  if (m.context_used != null && m.context_max == null) l.push(tp('ss.ctx_unknown_win'));
  if (m.context_used != null && m.context_max != null && m.percent == null
    && m.nature !== 'cumulative') l.push(tp('ss.ctx_over_win'));
  if (m.value_stale) l.push(tp('ss.ctx_stale'));
  return l.join(' · ');
}

/** @param {number|null} part @returns {GaugeView} */
export function workGauge(part) {
  if (part == null || !Number.isFinite(part)) {
    return { nom: tp('ss.gauge_work'), texte: '—', niveau: 'inconnu', part: 0,
      titre: tp('ss.gauge_work_unknown') };
  }
  const min = Math.round(part * 60);
  return { nom: tp('ss.gauge_work'), texte: `${min} min/h`, niveau: min > 0 ? 'travail' : 'zero',
    part: Math.max(0, Math.min(1, part)),
    titre: tp('ss.gauge_work_tip', { min }) };
}

// Hide context share when unreachable; cumulative counters are unmeasurable.
/**
 * @param {SessionMetrics|null} m
 * @param {boolean} [unreachable]
 * @returns {GaugeView}
 */
export function contextGauge(m, unreachable = false) {
  const name = tp('ss.gauge_ctx');
  const e = measureState(m);
  if (e === 'echec') return { nom: name, texte: tp('ss.ctx_fail'), niveau: 'echec', part: 0, titre: contextTitle(m) };
  if (unreachable || e == null || e === 'non_mesuree') {
    return { nom: name, texte: tp('ss.ctx_unmeasured'), niveau: 'inconnu', part: 0, titre: tp('ss.ctx_unmeasured_tip') };
  }
  if (e === 'cumul') return { nom: name, texte: tp('ss.ctx_unmeasurable'), niveau: 'cumul', part: 0, titre: contextTitle(m) };
  if (e === 'sans_fenetre' || e === 'depasse') {
    return { nom: name, texte: tp('ss.ctx_no_win', { val: contextText(m) }), niveau: 'inconnu', part: 0, titre: contextTitle(m) };
  }
  // `m` is non-null past the unmeasured branch; `Number(p)` is the coercion `p / 100` already did.
  const p = m?.percent;
  return { nom: name, texte: `${p} %`, niveau: e === 'perimee' ? 'perimee' : ringLevel(p),
    part: Math.max(0, Math.min(1, Number(p) / 100)), titre: contextTitle(m) || tp('ss.ctx_pct', { p }) };
}

// Hibernated session's pre-sleep measure is stale: never trigger a live alert (#1039).
/** @param {SessionLine} s @returns {boolean} */
export function contextTooLarge(s) {
  const p = s && s.metrics && s.metrics.percent != null ? s.metrics.percent : null;
  return !s.ended_at && !isHibernatedSession(s) && p != null && p > ALERT_THRESHOLD;
}

/**
 * @param {{metrics?: SessionMetrics|null}|null|undefined} x
 * @returns {number|null}
 */
export function contextPercent(x) {
  return x && x.metrics && x.metrics.percent != null ? x.metrics.percent : null;
}

/**
 * @template {ContextRow} T
 * @param {T[]|null|undefined} list
 * @param {number} [threshold]
 * @returns {T[]}
 */
export function contextAlerts(list, threshold = ALERT_THRESHOLD) {
  // A hibernated session's measure predates its sleep: no live context alert (#1039).
  return (list || []).filter((x) => {
    const p = contextPercent(x);
    return p != null && p > threshold && x.compaction_requested == null && !isHibernatedSession(x);
  }).sort((a, b) => (contextPercent(b) ?? 0) - (contextPercent(a) ?? 0));
}
