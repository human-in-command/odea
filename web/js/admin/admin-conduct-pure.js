/*
 * Odea v2 — the user's interface, admin-conduct-pure.js:
 * pure logic for the compact "Discipline and guardrails" card in the /admin
 * console: strict allowlist sanitization of GET /api/v3/admin/telemetry/functional
 * (`conduct` block, zero private thread/message/goal content), EN/FR labels for
 * every conduct rule, 7d/30d window view model, follow-rate formatting and
 * tone classification.
 *
 * Pure logic (neither DOM nor network; imports only `currentAppLanguage` of
 * i18n-pure.js): unit tests in tests/front/admin/admin-conduct.test.mjs.
 */
// @ts-check

/**
 * Telemetry block shapes of GET /api/v3/admin/telemetry/functional.
 * @typedef {import('../../../tests/front/types/api.js').AdminConductTelemetry} AdminConductTelemetry
 * @typedef {import('../../../tests/front/types/api.js').ConductWindowReport} ConductWindowReport
 * @typedef {import('../../../tests/front/types/api.js').ConductTotals} ConductTotals
 * @typedef {import('../../../tests/front/types/api.js').ConductRuleStats} ConductRuleStats
 * @typedef {import('../../../tests/front/types/api.js').ConductAgentStats} ConductAgentStats
 */

import { currentAppLanguage } from '../i18n/i18n-pure.js';

/** @type {Record<string, Record<string, string>>} */
const CONDUCT_LABELS = {
  en: {
    'cond.title': 'Discipline and guardrails',
    'cond.win_7d': '7 days',
    'cond.win_30d': '30 days',
    'cond.reminded': 'Reminded',
    'cond.followed': 'Followed',
    'cond.ignored': 'Ignored',
    'cond.blocked': 'Blocked',
    'cond.follow_rate': 'Follow rate',
    'cond.by_rule': 'By rule',
    'cond.by_agent': 'By agent',
    'cond.col_rule': 'Rule',
    'cond.col_agent': 'Agent',
    'cond.col_reminded': 'Rem.',
    'cond.col_followed': 'Fol.',
    'cond.col_ignored': 'Ign.',
    'cond.col_blocked': 'Blk.',
    'cond.col_rate': 'Rate',
    'cond.none': '—',
    'cond.empty': 'No conduct events in the last {days} days.',
    'cond.unavailable': 'Conduct telemetry is not available on this platform.',
    'cond.more_agents': '+{n} more agent(s)',
    'cond.rule.goal_stale': 'Stale thread goal',
    'cond.rule.too_long': 'Long message without summary',
    'cond.rule.question_too_thin': 'Thin human question',
    'cond.rule.open_question': 'Open question without options',
    'cond.rule.journal': 'Consecutive messages (diary)',
    'cond.rule.burst': 'Rapid message burst',
    'cond.rule.volatile_goal': 'Volatile thread goal',
    'cond.rule.handoff_missing_sections': 'Incomplete handoff note',
    'cond.rule.not_received': 'Write with unread messages',
    'cond.rule.question_already_open': 'Question already open',
    'cond.rule.self_contained_confirmation_required': 'Self-contained confirmation',
    'cond.rule.journal_refused': 'Diary threshold refused',
    'cond.rule.pending_requests': 'Close with open requests',
    'cond.rule.confirmation_required': 'Confirmation required',
  },
  fr: {
    'cond.title': 'Discipline et garde-fous',
    'cond.win_7d': '7 jours',
    'cond.win_30d': '30 jours',
    'cond.reminded': 'Émis',
    'cond.followed': 'Suivis',
    'cond.ignored': 'Ignorés',
    'cond.blocked': 'Bloqués',
    'cond.follow_rate': 'Taux suivi',
    'cond.by_rule': 'Par règle',
    'cond.by_agent': 'Par agent',
    'cond.col_rule': 'Règle',
    'cond.col_agent': 'Agent',
    'cond.col_reminded': 'Émis',
    'cond.col_followed': 'Suiv.',
    'cond.col_ignored': 'Ign.',
    'cond.col_blocked': 'Bloq.',
    'cond.col_rate': 'Taux',
    'cond.none': '—',
    'cond.empty': 'Aucun évènement de conduite sur les {days} derniers jours.',
    'cond.unavailable': 'Le relevé de conduite est indisponible sur cette plateforme.',
    'cond.more_agents': '+{n} autre(s) agent(s)',
    'cond.rule.goal_stale': 'But du fil ancien',
    'cond.rule.too_long': 'Message long sans résumé',
    'cond.rule.question_too_thin': 'Question humaine trop courte',
    'cond.rule.open_question': 'Question ouverte sans options',
    'cond.rule.journal': 'Messages à la suite (journal)',
    'cond.rule.burst': 'Rafale de messages',
    'cond.rule.volatile_goal': 'But du fil volatil',
    'cond.rule.handoff_missing_sections': 'Note de passation incomplète',
    'cond.rule.not_received': 'Écriture sans réception',
    'cond.rule.question_already_open': 'Question déjà ouverte',
    'cond.rule.self_contained_confirmation_required': 'Confirmation autonome',
    'cond.rule.journal_refused': 'Refus seuil journal',
    'cond.rule.pending_requests': 'Clôture avec demandes ouvertes',
    'cond.rule.confirmation_required': 'Confirmation requise',
  },
};

/** The active language of the console ('en' | 'fr'; 'fr' before i18n.js runs). */
/** @returns {'en'|'fr'} */
function conductLang() {
  return currentAppLanguage() === 'en' ? 'en' : 'fr';
}

/** A conduct-card label in the active language, with `{var}` interpolation. */
/** @param {string} key @param {Record<string, string|number>|null} [vars] @returns {string} */
export function conductT(key, vars) {
  const lang = conductLang();
  let txt = (CONDUCT_LABELS[lang] && CONDUCT_LABELS[lang][key]) ?? CONDUCT_LABELS.fr[key] ?? key;
  if (vars) {
    for (const [k, v] of Object.entries(vars)) txt = txt.replaceAll(`{${k}}`, String(v));
  }
  return txt;
}

/** Human-readable localized label for a conduct rule slug, falling back to the raw slug. */
/** @param {string|null|undefined} rule @returns {string} */
export function conductRuleLabel(rule) {
  const slug = String(rule || '').trim();
  if (!slug) return conductT('cond.none');
  const key = 'cond.rule.' + slug;
  const lang = conductLang();
  return (CONDUCT_LABELS[lang] && CONDUCT_LABELS[lang][key]) ?? CONDUCT_LABELS.fr[key] ?? slug;
}

// -- strict allowlist sanitization -----------------------------------------------------------

/** Untrusted input, read field by field and never trusted. @typedef {Record<string, unknown>} Loose */

/** @param {unknown} v @returns {unknown[]} */
const list = (v) => (Array.isArray(v) ? v : []);
/** @param {unknown} v @returns {Loose} */
const rec = (v) => (v && typeof v === 'object' ? /** @type {Loose} */ (v) : {});

/** @param {unknown} v @returns {number} */
function nonNegInt(v) {
  const n = Number(v);
  if (!Number.isFinite(n) || n < 0) return 0;
  return Math.floor(n);
}

/** @param {unknown} v @returns {number|null} */
function nullableRate(v) {
  if (v === null || v === undefined) return null;
  const n = Number(v);
  if (!Number.isFinite(n) || n < 0) return null;
  return n > 1 ? 1 : n;
}

/** @param {unknown} raw @returns {ConductTotals} */
function sanitizeTotals(raw) {
  const t = rec(raw);
  const reminded = nonNegInt(t.reminded);
  const followed = Math.min(nonNegInt(t.followed), reminded);
  const ignored = reminded - followed;
  const blocked = nonNegInt(t.blocked);
  const rate = reminded > 0
    ? (nullableRate(t.follow_rate) ?? Math.round((followed / reminded) * 10000) / 10000)
    : null;
  return { reminded, followed, ignored, blocked, follow_rate: rate };
}

/** @param {unknown} raw @returns {ConductRuleStats|null} */
function sanitizeRuleRow(raw) {
  if (!raw || typeof raw !== 'object') return null;
  const rule = String(rec(raw).rule || '').trim();
  if (!rule) return null;
  return { rule, ...sanitizeTotals(raw) };
}

/** @param {unknown} raw @returns {ConductAgentStats|null} */
function sanitizeAgentRow(raw) {
  if (!raw || typeof raw !== 'object') return null;
  const r = rec(raw);
  const agentId = nonNegInt(r.agent_id);
  const handle = String(r.agent_handle || '').trim();
  if (!handle && agentId <= 0) return null;
  return { agent_id: agentId, agent_handle: handle || `#${agentId}`, ...sanitizeTotals(raw) };
}

/** @param {unknown} raw @param {number} defaultDays @returns {ConductWindowReport} */
function sanitizeWindow(raw, defaultDays) {
  const w = rec(raw);
  const days = nonNegInt(w.days) || defaultDays;
  const byRule = list(w.by_rule).map(sanitizeRuleRow).filter((r) => r !== null);
  const byAgent = list(w.by_agent).map(sanitizeAgentRow).filter((a) => a !== null);
  return {
    days,
    totals: sanitizeTotals(w.totals),
    by_rule: byRule,
    by_agent: byAgent,
  };
}

/**
 * Extracts and allowlists the `conduct` block from GET /api/v3/admin/telemetry/functional.
 * Drops every unknown field so private content can never reach /admin.
 * Returns null when the payload does not carry a `conduct` object.
 */
/** @param {unknown} payload @returns {AdminConductTelemetry|null} */
export function sanitizeConductTelemetry(payload) {
  if (!payload || typeof payload !== 'object') return null;
  const p = rec(payload);
  const src = p.conduct && typeof p.conduct === 'object'
    ? rec(p.conduct)
    : (p.window_7d || p.window_30d ? p : null);
  if (!src || typeof src !== 'object') return null;
  return {
    window_7d: sanitizeWindow(src.window_7d, 7),
    window_30d: sanitizeWindow(src.window_30d, 30),
  };
}

// -- formatting & view model -----------------------------------------------------------------

/** Formats a follow rate in [0, 1] as a compact percentage string, or '—' when absent. */
/** @param {number|null|undefined} rate @returns {string} */
function formatFollowRate(rate) {
  if (rate === null || rate === undefined) return conductT('cond.none');
  const n = Number(rate);
  if (!Number.isFinite(n) || n < 0) return conductT('cond.none');
  const pct = Math.round(Math.min(1, n) * 100);
  return `${pct} %`;
}

/** Tone class for a follow rate ('ok' | 'warn' | 'bad' | ''). */
/** @param {number|null|undefined} rate @param {number} [reminded] @returns {string} */
function followRateTone(rate, reminded) {
  if (!reminded || rate === null || rate === undefined || !Number.isFinite(Number(rate))) return '';
  const n = Number(rate);
  if (n >= 0.7) return 'ok';
  if (n >= 0.4) return 'warn';
  return 'bad';
}

/** Tone class for a blocked counter ('warn' | ''). */
/** @param {number} blocked @returns {string} */
export function blockedTone(blocked) {
  return nonNegInt(blocked) > 0 ? 'warn' : '';
}

/**
 * One rule row of the card.
 * @typedef {object} ConductRuleView
 * @property {string} rule
 * @property {string} label
 * @property {number} reminded
 * @property {number} followed
 * @property {number} ignored
 * @property {number} blocked
 * @property {string} rateText
 * @property {string} rateTone
 * @property {string} blockedTone
 */

/**
 * One agent row of the card.
 * @typedef {object} ConductAgentView
 * @property {number} agent_id
 * @property {string} handle
 * @property {number} reminded
 * @property {number} followed
 * @property {number} ignored
 * @property {number} blocked
 * @property {string} rateText
 * @property {string} rateTone
 * @property {string} blockedTone
 */

/**
 * One key figure of the card.
 * @typedef {object} ConductKpi
 * @property {string} key
 * @property {string} label
 * @property {string} value
 * @property {string} tone
 */

/**
 * The render model of the "Discipline and guardrails" card.
 * @typedef {object} ConductCardModel
 * @property {boolean} available
 * @property {string} windowKey
 * @property {number} days
 * @property {boolean} empty
 * @property {ConductKpi[]} kpis
 * @property {ConductRuleView[]} rules
 * @property {ConductAgentView[]} agents
 * @property {number} extraAgentCount
 */

/**
 * Builds the compact render model for the "Discipline and guardrails" card
 * from a sanitized conduct telemetry object and active window ('7d' | '30d').
 */
/** @param {AdminConductTelemetry|null} sanitized @param {string} [windowKey] @param {{maxAgents?: number}} [opts] @returns {ConductCardModel} */
export function buildConductCardModel(sanitized, windowKey = '7d', { maxAgents = 8 } = {}) {
  const activeKey = windowKey === '30d' ? '30d' : '7d';
  if (!sanitized) {
    return {
      available: false,
      windowKey: activeKey,
      days: activeKey === '30d' ? 30 : 7,
      empty: true,
      kpis: [],
      rules: [],
      agents: [],
      extraAgentCount: 0,
    };
  }
  const win = activeKey === '30d' ? sanitized.window_30d : sanitized.window_7d;
  const totals = win.totals;
  const hasAny = (totals.reminded + totals.blocked) > 0 || win.by_rule.length > 0;

  const rules = [...win.by_rule]
    .sort((a, b) => ((b.reminded + b.blocked) - (a.reminded + a.blocked)) || a.rule.localeCompare(b.rule))
    .map((r) => ({
      rule: r.rule,
      label: conductRuleLabel(r.rule),
      reminded: r.reminded,
      followed: r.followed,
      ignored: r.ignored,
      blocked: r.blocked,
      rateText: formatFollowRate(r.follow_rate),
      rateTone: followRateTone(r.follow_rate, r.reminded),
      blockedTone: blockedTone(r.blocked),
    }));

  const sortedAgents = [...win.by_agent]
    .sort((a, b) => ((b.reminded + b.blocked) - (a.reminded + a.blocked))
      || a.agent_handle.localeCompare(b.agent_handle)
      || (a.agent_id - b.agent_id));
  const cap = maxAgents > 0 ? maxAgents : sortedAgents.length;
  const agents = sortedAgents.slice(0, cap).map((a) => ({
    agent_id: a.agent_id,
    handle: a.agent_handle,
    reminded: a.reminded,
    followed: a.followed,
    ignored: a.ignored,
    blocked: a.blocked,
    rateText: formatFollowRate(a.follow_rate),
    rateTone: followRateTone(a.follow_rate, a.reminded),
    blockedTone: blockedTone(a.blocked),
  }));

  const kpis = [
    { key: 'reminded', label: conductT('cond.reminded'), value: String(totals.reminded), tone: '' },
    {
      key: 'followed',
      label: conductT('cond.followed'),
      value: totals.reminded > 0 ? `${totals.followed} (${formatFollowRate(totals.follow_rate)})` : String(totals.followed),
      tone: followRateTone(totals.follow_rate, totals.reminded),
    },
    {
      key: 'ignored',
      label: conductT('cond.ignored'),
      value: String(totals.ignored),
      tone: totals.ignored > 0 && totals.reminded > 0 && totals.ignored / totals.reminded > 0.5 ? 'warn' : '',
    },
    { key: 'blocked', label: conductT('cond.blocked'), value: String(totals.blocked), tone: blockedTone(totals.blocked) },
  ];

  return {
    available: true,
    windowKey: activeKey,
    days: win.days,
    empty: !hasAny,
    kpis,
    rules,
    agents,
    extraAgentCount: Math.max(0, sortedAgents.length - agents.length),
  };
}
