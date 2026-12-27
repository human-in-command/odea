// @ts-check

import { tn, tp } from '../i18n/i18n-pure.js';
import { working } from '../activity/activity-pure.js';
import { isHibernatedSession } from './warm-hibernate-pure.js';
import { isHandingOverSession } from './handoff-pure.js';
import { contextPercent as pct } from './sessions-gauges-pure.js';
import { SESSION_PERIODS, sessionAccountKey, sessionEstimatedCost, sessionPeriods,
  sessionUsageTokens } from './sessions-usage-pure.js';
export * from './session-row-pure.js';

export {
  GAUGE_THRESHOLD, ALERT_THRESHOLD, ringLevel, maxText, measureState,
  contextText, contextTitle, workGauge, contextGauge, contextTooLarge, contextAlerts,
} from './sessions-gauges-pure.js';

export {
  SESSION_PERIODS, sessionAccountKey, sessionEstimatedCost, sessionPeriods,
  sessionUsageTokens, sessionUsageText, sessionUsageTitle, usageCostText, usageTokensText,
} from './sessions-usage-pure.js';

/** @typedef {import('./session-row-pure.js').SessionLine} SessionLine */
/** A session of GET /api/v3/ui/overview: its repository and its palette slot or colour. @typedef {{repo?: string|null, color_slot?: number|null, color_hex?: string|null}} OverviewSession */
/** A thread of GET /api/v3/ui/overview, as generated. @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThread} OverviewThread */
/** @typedef {{id: number, subject?: string|null}} ThreadRef */
/** A group of "At work": its thread (null without one), its heat, its sessions. @typedef {{fil: ThreadRef|null, recents: number, sessions: SessionLine[]}} ThreadGroup */
/** The three columns of the open sessions. @typedef {{nettoyer: Array<{s: SessionLine, raison: string}>, travail: SessionLine[], veille: SessionLine[]}} Filing */
/** One dimension of the filter bar: the value(s) of a session (`of`), and its words (`name`). @typedef {{key: string, label: string, of: (s: SessionLine) => string|string[]|null, name: (value: string) => string}} SessionDim */
/** The words of the filter bar's values. @typedef {{tool: (value: string) => string, model: (value: string) => string, baseModel: (value: string|null) => string, end: (value: string|null) => string}} DimNames */

// Single shared formatter; include repo with random code unless repo is absent/'aucun'.
/**
 * @param {string|null|undefined} roleName @param {string|null|undefined} code @param {string|null|undefined} repo @returns {string|null}
 */
export function displayName(roleName, code, repo) {
  if (roleName) return roleName;
  if (!code) return null;
  return repo && repo !== 'aucun' ? `${repo} · ${code}` : code;
}

const NO_MACHINE = 'sans poste';
const NO_REPO = 'aucun';

/**
 * @param {SessionLine|null|undefined} s @returns {string}
 */
export function lineState(s) {
  if (!s || s.ended_at || isHibernatedSession(s)) return 'injoignable';
  // Keep will_not_answer distinct from unreachable (which means no response) (#895).
  if (s.state === 'will_not_answer') return 'sans_reponse';
  if (s.state === 'listening') return 'ecoute';
  if (s.state === 'busy') return 'occupee';
  return 'injoignable';
}

/**
 * @param {SessionLine[]|null|undefined} lines @param {string} key @returns {SessionLine[]}
 */
export function sortSessions(lines, key) {
  const l = [...(lines || [])];
  if (key === 'tokens' || key === 'cost') {
    const value = key === 'tokens' ? sessionUsageTokens : sessionEstimatedCost;
    return l.map((s, i) => ({ s, i })).sort((a, b) => {
      const va = value(a.s); const vb = value(b.s);
      if (va == null && vb == null) return a.i - b.i;
      if (va == null) return 1;
      if (vb == null) return -1;
      return vb - va || a.i - b.i;
    }).map((x) => x.s);
  }
  if (key !== 'contexte') return l;
  return l.map((s, i) => ({ s, i })).sort((a, b) => {
    const paAt = pct(a.s); const pb = pct(b.s);
    if (paAt == null && pb == null) return a.i - b.i;
    if (paAt == null) return 1;
    if (pb == null) return -1;
    return pb - paAt || a.i - b.i;
  }).map((x) => x.s);
}

/**
 * @param {SessionLine[]|null|undefined} lines @returns {{joignables: SessionLine[], injoignables: SessionLine[]}}
 */
export function groupOpen(lines) {
  /** @type {SessionLine[]} */ const reachable = [];
  /** @type {SessionLine[]} */ const unreachableOnes = [];
  for (const s of lines || []) (lineState(s) === 'injoignable' ? unreachableOnes : reachable).push(s);
  return { joignables: reachable, injoignables: unreachableOnes };
}

/** Open-session summary. @param {SessionLine[]|null|undefined} lines */
export function openSummary(lines) {
  const openOnes = (lines || []).filter((s) => !s.ended_at && !isHibernatedSession(s));
  /** @type {{nom: string, pourcentage: number}|null} */
  let highest = null;
  for (const s of openOnes) {
    const p = pct(s);
    if (lineState(s) === 'injoignable' || p == null) continue;
    if (!highest || p > highest.pourcentage) {
      highest = { nom: displayName(s.role, s.code, s.repo) || s.display_name || tp('ss.session_n', { id: s.id }), pourcentage: p };
    }
  }
  return {
    open: openOnes.length,
    ecoute: openOnes.filter((s) => lineState(s) === 'ecoute').length,
    midTurn: openOnes.filter((s) => s.metrics && s.metrics.in_turn).length,
    injoignables: openOnes.filter((s) => lineState(s) === 'injoignable').length,
    plusHaut: highest,
  };
}

/**
 * @template T @param {T[]|null|undefined} threads @param {number} max @returns {{visibles: T[], reste: number}}
 */
export function shortenedThreads(threads, max) {
  const l = threads || [];
  return { visibles: l.slice(0, max), reste: Math.max(0, l.length - max) };
}

const MACHINE_PREFIX = '/sessions/machine/';

/** Machine route path. @param {string} machineName @returns {string} */
export function machineSessionsPath(machineName) {
  return MACHINE_PREFIX + encodeURIComponent(machineName);
}

/**
 * @param {string|null|undefined} filePath @returns {string|null}
 */
export function machineFromPath(filePath) {
  const h = String(filePath || '');
  if (!h.startsWith(MACHINE_PREFIX)) return null;
  const raw = h.slice(MACHINE_PREFIX.length);
  if (!raw) return null;
  try { return decodeURIComponent(raw); } catch (e) { return raw; }
}

/** End-in-Odea-only tag. @param {string|null|undefined} mode @returns {string|null} */
export function endException(mode) {
  return mode === 'odea_only' ? tp('ss.end_odea_only') : null;
}

/** Group open sessions by machine. @param {SessionLine[]|null|undefined} lines */
export function groupByMachine(lines) {
  /** @type {Map<string, SessionLine[]>} */
  const byHost = new Map();
  for (const s of lines || []) {
    const machineEntry = s.machine || '';
    const list = byHost.get(machineEntry) || [];
    list.push(s);
    byHost.set(machineEntry, list);
  }
  return [...byHost.entries()]
    .sort(([a], [b]) => Number(a === '') - Number(b === '') || a.localeCompare(b, 'fr'))
    .map(([machineEntry, l]) => ({ cle: `poste:${machineEntry}`, titre: machineEntry || tp('ss.no_host'), lignes: l }));
}

// Group by machine only when >= 2 machines exist so single-host views stay flat.
/** True with >= 2 machines. @param {SessionLine[]|null|undefined} lines @returns {boolean} */
export function regroup(lines) {
  return new Set((lines || []).map((s) => s.machine || '')).size > 1;
}

/**
 * @param {SessionLine[]|null|undefined} lines @param {Set<number>} selected @param {(s: SessionLine) => boolean} checkable
 */
export function selectionState(lines, selected, checkable) {
  const checkables = (lines || []).filter(checkable);
  const checkedOnes = checkables.filter((s) => selected.has(s.id)).length;
  return { cochables: checkables.length, cochees: checkedOnes,
    etat: !checkedOnes ? 'aucune' : checkedOnes === checkables.length ? 'toutes' : 'partielle' };
}

/**
 * @param {SessionLine[]|null|undefined} lines @param {Set<number>} selected @param {(s: SessionLine) => boolean} checkable @returns {Set<number>}
 */
export function toggleSelection(lines, selected, checkable) {
  const after = new Set(selected);
  const checkables = (lines || []).filter(checkable);
  const allOnes = checkables.length > 0 && checkables.every((s) => selected.has(s.id));
  for (const s of checkables) { if (allOnes) after.delete(s.id); else after.add(s.id); }
  return after;
}

/** Stored folded group keys. @param {string|null|undefined} text @returns {Set<string>} */
export function readFolds(text) {
  try {
    // JSON.parse coerces non-strings; String() keeps null/undefined handled as invalid JSON.
    const v = JSON.parse(String(text));
    return new Set(Array.isArray(v) ? v.filter((x) => typeof x === 'string') : []);
  } catch (e) { return new Set(); }
}

/** The folded groups, ready to be stored (stable order). @param {Set<string>} folded @returns {string} */
export function writtenFolds(folded) { return JSON.stringify([...folded].sort()); }

/** The folds after a group is opened or folded; a copy. @param {Set<string>} folded @param {string} key @param {boolean} opened @returns {Set<string>} */
export function withFold(folded, key, opened) {
  const after = new Set(folded);
  if (opened) after.delete(key); else after.add(key);
  return after;
}

/** A group is open while it has not been folded. @param {Set<string>} folded @param {string} key @returns {boolean} */
export function isOpen(folded, key) { return !folded.has(key); }

const CONTEXT_THRESHOLDS = [50, 75];

const NO_ACCOUNT = 'no-account';

// Context and period buckets are cumulative (>=50% also matches >=75%, 24h<=7d<=30d).
/**
 * @param {boolean} ended @param {DimNames} names @param {number} [nowMs] @returns {SessionDim[]}
 */
export function sessionDims(ended, names, nowMs = Date.now()) {
  return [
    { key: 'machine', label: tp('ss.machine'), of: (s) => s.machine || NO_MACHINE,
      name: (m) => (m === NO_MACHINE ? tp('ss.no_host') : m) },
    { key: 'project', label: tp('usage.repo'), of: (s) => s.repo || NO_REPO,
      name: (r) => (r === NO_REPO ? tp('ss.no_repo') : r) },
    // `null` for `undefined`: the filter bar drops both (`x != null`).
    { key: 'tool', label: tp('ss.tool'), of: (s) => s.tool || s.agent_type || null, name: names.tool },
    { key: 'model', label: tp('usage.model'), of: (s) => names.baseModel(s.model), name: names.model },
    { key: 'account', label: tp('ss.f_account'), of: (s) => sessionAccountKey(s) || NO_ACCOUNT,
      name: (a) => (a === NO_ACCOUNT ? tp('ss.no_account') : a) },
    { key: 'period', label: tp('ss.f_period'), of: (s) => sessionPeriods(s, nowMs),
      name: (p) => tp((SESSION_PERIODS.find(([k]) => k === p) || ['', 'ss.period_24h'])[1]) },
    ended
      ? { key: 'end', label: tp('ss.col_end_reason'), of: (s) => s.end_reason, name: names.end }
      : { key: 'context', label: tp('ss.gauge_ctx'), name: (n) => `≥ ${n} %`,
        of: (s) => { const p = pct(s); return CONTEXT_THRESHOLDS.filter((n) => p != null && p >= n).map(String); } },
  ];
}

// Leaving a machine route clears only the machine filter that route set.
/** Machine filter update. @param {string[]|null|undefined} held @param {string|null|undefined} before @param {string|null|undefined} now @returns {string[]} */
export function machineFilter(held, before, now) {
  if (before === now) return held || [];
  if (now) return [now];
  return held && held.length === 1 && held[0] === before ? [] : held || [];
}

/** @param {SessionLine|null|undefined} s @returns {boolean} */
const inTurn = (s) => !!(s && s.metrics && s.metrics.in_turn);

/** Cleanup cause. @param {SessionLine} s @returns {string|null} */
function cleanCause(s) {
  if (lineState(s) === 'injoignable') return 'injoignable';
  if (s.no_open_thread) return 'sans_fil';
  return null;
}

/** Working fallback when activity fetch is missing. @param {SessionLine} s @param {number} now */
function workingLine(s, now) {
  /** @type {{source?: string, at?: string|null}} */
  const da = (s && s.last_activity) || {};
  return working({ in_turn: inTurn(s) || lineState(s) === 'occupee',
    last_message_at: da.source === 'message' ? da.at : null }, now);
}

/** @type {Record<string, number>} */
const REASON_ORDER = { injoignable: 0, sans_fil: 1 };

// Waiting sessions stay on standby (never cleanup); working beats missing open thread.
/** Open sessions filed into columns. @param {SessionLine[]|null|undefined} lines @param {number} now
 * @param {Set<number>|null} [workingOnes] @param {Map<number, string>|null} [states] @returns {Filing} */
export function arrangeSessions(lines, now, workingOnes = null, states = null) {
  /** @type {Array<{s: SessionLine, raison: string}>} */ const clean = [];
  /** @type {SessionLine[]} */ const deck = [];
  /** @type {SessionLine[]} */ const eve = [];
  for (const s of lines || []) {
    if (s.ended_at || isHibernatedSession(s)) continue;
    const atWork = workingOnes ? workingOnes.has(s.id) : workingLine(s, now);
    const waits = !!states && states.get(s.id) === 'waiting';
    const cause = atWork || waits ? null : cleanCause(s);
    if (atWork) deck.push(s);
    else if (cause) clean.push({ s, raison: cause });
    else eve.push(s);
  }
  clean.sort((a, b) => REASON_ORDER[a.raison] - REASON_ORDER[b.raison]);
  return { nettoyer: clean, travail: deck, veille: eve };
}

/** Displayed state with mid-turn precedence. @param {SessionLine|null|undefined} s @returns {string} */
export function shownState(s) {
  const e = lineState(s);
  if (e === 'sans_reponse') return e;
  if (e !== 'injoignable' && isHandingOverSession(s)) return 'passation';
  return e !== 'injoignable' && inTurn(s) ? 'tour' : e;
}

/** @param {SessionLine|null|undefined} s */
const threadsOf = (s) => ((s && s.threads && s.threads.open) || []).filter((f) => f.participating);

/** At-work sessions grouped by thread. @param {SessionLine[]|null|undefined} sessions @param {OverviewThread[]|null|undefined} threadList @returns {ThreadGroup[]} */
export function groupByThread(sessions, threadList) {
  /** @type {Map<number, OverviewThread>} */
  const byId = new Map();
  for (const t of threadList || []) byId.set(t.id, t);
  /** @type {Map<number|null, ThreadGroup & {lastActivity: number}>} */
  const groups = new Map();
  for (const s of sessions || []) {
    const threads = threadsOf(s);
    /** @type {ThreadRef|null} */ let chosen = null;
    /** @type {number[]|null} */ let key = null;
    for (const f of threads) {
      const t = byId.get(f.id);
      if (!t) continue;
      const pair = (t.sessions || []).find((x) => x.code === s.code);
      const k = [pair ? pair.recent || 0 : 0, t.recent || 0, Date.parse(t.last_activity_at || '') || 0];
      if (!key || k[0] > key[0] || (k[0] === key[0] && (k[1] > key[1] || (k[1] === key[1] && k[2] > key[2])))) {
        key = k; chosen = f;
      }
    }
    if (!chosen) chosen = threads[0] || null;
    const id = chosen ? chosen.id : null;
    let group = groups.get(id);
    if (!group) {
      const t = id != null ? byId.get(id) : null;
      group = { fil: chosen ? { id: chosen.id, subject: chosen.subject } : null,
        recents: t ? t.recent || 0 : 0, lastActivity: t ? Date.parse(t.last_activity_at || '') || 0 : 0, sessions: [] };
      groups.set(id, group);
    }
    group.sessions.push(s);
  }
  return [...groups.values()]
    .sort((a, b) => Number(a.fil === null) - Number(b.fil === null) || b.recents - a.recents || b.lastActivity - a.lastActivity)
    .map(({ fil: thread, recents: recentOnes, sessions: l }) => ({ fil: thread, recents: recentOnes, sessions: l }));
}

/** Flattened at-work sessions in thread order. @param {ThreadGroup[]|null|undefined} groups @returns {Array<{s: SessionLine, fil: ThreadRef|null}>} */
export function flattenByThread(groups) {
  return (groups || []).flatMap((g) => g.sessions.map((s) => ({ s, fil: g.fil })));
}

/**
 * @param {SessionLine[]|null|undefined} sessions @returns {Array<{depot: string|null, sessions: SessionLine[]}>}
 */
export function groupByRepo(sessions) {
  /** @type {Map<string|null, SessionLine[]>} */
  const g = new Map();
  for (const s of sessions || []) {
    const d = s.repo && s.repo !== 'aucun' ? s.repo : null;
    const list = g.get(d) || [];
    list.push(s);
    g.set(d, list);
  }
  return [...g.entries()]
    .sort(([a, la], [b, lb]) => Number(a === null) - Number(b === null) || lb.length - la.length
      || String(a).localeCompare(String(b), 'fr'))
    .map(([repo, l]) => ({ depot: repo, sessions: l }));
}

/** How many sessions are in each column, and in all. @param {Filing} filing */
export function filedCounts(filing) {
  const n = { nettoyer: filing.nettoyer.length, travail: filing.travail.length, veille: filing.veille.length };
  return { '': n.nettoyer + n.travail + n.veille, ...n };
}

/**
 * @param {SessionLine[]|null|undefined} lines @returns {Array<{machine: string, n: number}>}
 */
export function countMachines(lines) {
  /** @type {Map<string, number>} */
  const g = new Map();
  for (const s of lines || []) {
    const m = s.machine || '';
    g.set(m, (g.get(m) || 0) + 1);
  }
  return [...g.entries()].sort(([a, x], [b, y]) => y - x || a.localeCompare(b, 'fr'))
    .map(([machineName, n]) => ({ machine: machineName, n }));
}

/** @param {unknown} t @returns {string} */
const flat = (t) => String(t || '').normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase();

/**
 * @param {SessionLine[]|null|undefined} lines @param {string|null|undefined} q @returns {SessionLine[]}
 */
export function searchSessions(lines, q) {
  const words = flat(q).split(/\s+/).filter(Boolean);
  const l = [...(lines || [])];
  if (!words.length) return l;
  return l.filter((s) => {
    const text = flat([displayName(s.role, s.code, s.repo), s.display_name, s.code, s.repo, s.machine, s.model,
      ...threadsOf(s).map((f) => f.subject)].filter(Boolean).join(' '));
    return words.every((m) => text.includes(m));
  });
}

// Repository colors mirror overview Network palette slots; never synthesized locally.
/**
 * @param {OverviewSession[]|null|undefined} ovSessions @returns {Map<string, number>}
 */
export function repoSlots(ovSessions) {
  /** @type {Map<string, number>} */
  const m = new Map();
  for (const s of ovSessions || []) {
    if (s.repo && typeof s.color_slot === 'number' && Number.isInteger(s.color_slot) && !m.has(s.repo)) m.set(s.repo, s.color_slot);
  }
  return m;
}

/**
 * @param {OverviewSession[]|null|undefined} ovSessions @returns {Map<string, string>}
 */
export function repoColors(ovSessions) {
  /** @type {Map<string, string>} */
  const m = new Map();
  for (const s of ovSessions || []) {
    const c = typeof s.color_hex === 'string' && /^#[0-9a-f]{6}$/i.test(s.color_hex) ? s.color_hex.toLowerCase() : null;
    if (s.repo && c && !m.has(s.repo)) m.set(s.repo, c);
  }
  return m;
}

/** Selection end effect summary. @param {string[]|null|undefined} modes @returns {string} */
export function selectionEffect(modes) {
  /** @type {Record<string, number>} */
  const n = { process: 0, odea_only: 0, requested: 0, none: 0 };
  for (const m of modes || []) n[m in n ? m : 'none'] += 1;
  return [
    n.process ? tn('ss.eff_proc', n.process) : null,
    n.odea_only ? tn('ss.eff_agora', n.odea_only) : null,
    n.requested ? tn('ss.eff_req', n.requested) : null,
    n.none ? tn('ss.eff_cant', n.none) : null,
  ].filter(Boolean).join(' · ');
}

/** Cleanup group button state. @param {string[]|null|undefined} modes @returns {{n: number, libelle: string, desactive: boolean}} */
export function cleanButton(modes) {
  const n = (modes || []).filter((m) => m === 'process' || m === 'odea_only').length;
  if (!n) return { n, libelle: tp('ss.none_endable'), desactive: true };
  return { n, libelle: n === 1 ? tp('ss.end_one') : tp('ss.end_many', { n }), desactive: false };
}

/**
 * @template T @param {T[]|null|undefined} lines @param {number} max @param {boolean} expanded @returns {{visibles: T[], reste: number}}
 */
export function limitTo(lines, max, expanded) {
  const l = lines || [];
  return expanded || l.length <= max + 1 ? { visibles: l, reste: 0 }
    : { visibles: l.slice(0, max), reste: l.length - max };
}

/** @type {Record<string, string>} */
export const END_KEYS = {
  stop_requested: 'ss.fin_stopped',
  handoff: 'ss.fin_handoff',
  hibernated: 'ss.fin_hibernated',
  session_left: 'ss.fin_left',
  failed: 'ss.fin_failed',
  expired: 'ss.fin_expired',
  token_revoked: 'ss.fin_revoked',
  detached: 'ss.fin_ended',
  restarted: 'ss.fin_relaunched',
};

/**
 * @param {string | null | undefined} reason
 * @returns {string}
 */
export const endLabel = (reason) => {
  const key = typeof reason === 'string' && Object.hasOwn(END_KEYS, reason) ? END_KEYS[reason] : 'ss.fin_ended';
  return tp(key);
};
