// @ts-check

/**
 * @typedef {import('../../../tests/front/types/api.generated.js').Reply<'GET /api/v3/ui/settings/auto-handoff'>} AutoHandoffSettings
 */

/**
 * @typedef {import('./session-row-pure.js').SessionLine} SessionLine
 */

import { tn, tp } from '../i18n/i18n-pure.js';

/** @param {number|null|undefined} n @returns {string} */
export function k(n) {
  if (n == null || !Number.isFinite(Number(n))) return '?';
  return `${Math.round(Number(n) / 1000)} k`;
}

/**
 * @param {AutoHandoffSettings|null|undefined} r
 * @returns {{texte: string, etat: string, titre: string}|null}
 */
export function button(r) {
  if (!r) return null;
  const state = r.active ? 'marche' : 'arret';
  const text = r.active ? `${tp('ra.label')} · ${k(r.threshold)}` : tp('ra.label_off');
  const day = r.today ? ` · ${counter(r.today)}` : '';
  const title = r.active
    ? tp('ra.on_tip', { seuil: k(r.threshold), jour: day })
    : tp('ra.off_tip', { jour: day });
  return { texte: text, etat: state, titre: title };
}

/** @param {number|null|undefined} n @returns {string} */
export function counter(n) {
  if (!n) return '';
  return tn('ra.today', n);
}

/**
 * @param {AutoHandoffSettings|null|undefined} r
 * @returns {Array.<{valeur: number, texte: string, choisi: boolean, defaut: boolean}>}
 */
export function thresholds(r) {
  if (!r) return [];
  const l = new Set((r.proposed || []).filter((v) => v >= (r.min || 0) && v <= (r.max || Infinity)));
  if (r.threshold != null) l.add(r.threshold);
  return [...l].sort((a, b) => a - b).map((v) => ({ valeur: v, texte: k(v),
    choisi: v === r.threshold, defaut: v === r.default }));
}

/** @param {AutoHandoffSettings|null|undefined} r @returns {string} */
export function explanation(r) {
  if (!r) return '';
  return tp('ra.explain', { seuil: k(r.threshold) });
}

/**
 * @param {SessionLine|null|undefined} s
 * @returns {Array.<{texte: string, titre: string}>}
 */
export function tags(s) {
  /** @type {Array.<{texte: string, titre: string}>} */
  const l = [];
  if (!s) return l;
  const r = s.handoff;
  if (r && r.trigger === 'auto' && (r.state === 'handoff_note' || r.state === 'launch')) {
    l.push({ texte: tp('ra.tag'), titre: tp('ra.requested_tip', { contexte: k(r.triggered_context), seuil: k(r.triggered_threshold) }) });
  } else if (s.takeover_of && s.takeover_of.trigger === 'auto') {
    l.push({ texte: tp('ra.tag'), titre: tp('ra.from_tip', { nom: s.takeover_of.name || `n° ${s.takeover_of.id}` }) });
  }
  return l;
}

/**
 * @param {{trigger?: string, context?: number, threshold?: number}|null} d
 * @returns {string|null}
 */
export function mentionText(d) {
  if (!d || d.trigger !== 'auto') return null;
  if (d.context && d.threshold) return tp('ra.mention_measured', { contexte: k(d.context), seuil: k(d.threshold) });
  return tp('ra.mention');
}

/**
 * @param {AutoHandoffSettings|null|undefined} r
 * @returns {{texte: string, titre: string}|null}
 */
export function wakeupsPauseIndicator(r) {
  if (!r || !r.wakeups_paused) return null;
  return {
    texte: tp('ra.wakeups_paused_badge'),
    titre: tp('ra.wakeups_paused_tip'),
  };
}

/**
 * @param {AutoHandoffSettings|null|undefined} r
 * @returns {{actif: boolean, label: string, aide: string, prochain: {wakeups_paused: boolean}}}
 */
export function wakeupsPauseSwitch(r) {
  const on = !!(r && r.wakeups_paused);
  return {
    actif: on,
    label: tp('ra.wakeups_pause_title'),
    aide: tp('ra.wakeups_pause_explain'),
    prochain: { wakeups_paused: !on },
  };
}
