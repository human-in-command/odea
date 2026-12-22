// @ts-check
/*
 * Odea v2 — the user's interface, sessions-pure.js:
 * the logic of the enriched "Sessions" screen and of the "For You" alert line (the owner
 * chose: alert beyond 85% of context). Session context leaves "For You" for a column of
 * Sessions; "For You" only keeps a line when a session passes the threshold.
 *
 * A row is that of GET /api/v3/ui/sessions (`etat`, `ended_at`, `machine`,
 * `mesures`…); a "For You" row is that of `context_sessions` (`session_id`, `metrics`,
 * `compaction_requested`).
 *
 * The displayed name of a session without a role (`displayName`).
 * The dimensions of the filter bar (`sessionDims`).
 * Sessions v2, arranged by what there is to do (To clean up, At work per thread, On standby
 * per repository), search, real effect of the selection. Known activity
 * arranges At work / On standby, one card per session.
 *
 * Pure logic, neither DOM nor network (the "working" rule comes from activity-pure.js, itself
 * pure): unit tests in tests/front/sessions/sessions.test.mjs,
 * tests/front/sessions/batch-handoff.test.mjs, tests/front/sessions/session-display-name.test.mjs,
 * tests/front/sessions/sessions-arrangement.test.mjs.
 */

import { tn, tp } from '../i18n/i18n-pure.js';
import { working } from '../activity/activity-pure.js';
import { isHibernatedSession } from './warm-hibernate-pure.js';
import { contextPercent as pct } from './sessions-gauges-pure.js';
import { SESSION_PERIODS, sessionAccountKey, sessionEstimatedCost, sessionPeriods,
  sessionUsageTokens } from './sessions-usage-pure.js';
// The row types of the Sessions view, re-exported for the screens (typedefs only).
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

/** The catalog key of each identity proof the list may carry (closed list of `identity_proof`). */
const IDENTITY_KEYS = /** @type {Record<string, string>} */ (Object.freeze({
  session_secret: 'ss.identity_session_secret',
  machine_token: 'ss.identity_machine_token',
}));

/**
 * The catalog key of the identity line of a session, or null for a value the screens do not
 * know: the line is then left out, never a guess.
 * @param {string|null|undefined} proof the session's `identity_proof`
 * @returns {string|null}
 */
export function identityProofKey(proof) {
  return typeof proof === 'string' && Object.prototype.hasOwnProperty.call(IDENTITY_KEYS, proof)
    ? IDENTITY_KEYS[proof] : null;
}

/**
 * THE displayed name of a session: its role if set, otherwise "repository · code"
 * ("nomad-control · janeh"): a randomly drawn code does not tell the human whom they are
 * talking to, the repository does; the code alone without a known repository (absent, empty
 * or "none"), null without role or code (the caller has its fallback). A single function,
 * reused everywhere (`nomSession` of core.js, "For You" cards).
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
 * The state of a row, among the three of the interface (the same computation as `etatSession`
 * of core.js, on the Sessions view fields).
 * @param {SessionLine|null|undefined} s @returns {string}
 */
export function lineState(s) {
  if (!s || s.ended_at || isHibernatedSession(s)) return 'injoignable';
  // Open and reachable, but it will not answer for now: its own state, with its
  // reason (#895) — never "unreachable", which says nothing comes back.
  if (s.state === 'will_not_answer') return 'sans_reponse';
  if (s.state === 'listening') return 'ecoute';
  if (s.state === 'busy') return 'occupee';
  return 'injoignable';
}

/**
 * Sorts a copy: `activite` keeps the server order (most recently active first); `contexte`
 * puts the fullest first, sessions without a measure last, ties in the order received.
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
 * The unreachable ones apart (grouped at the bottom of the screen), order kept.
 * @param {SessionLine[]|null|undefined} lines @returns {{joignables: SessionLine[], injoignables: SessionLine[]}}
 */
export function groupOpen(lines) {
  /** @type {SessionLine[]} */ const reachable = [];
  /** @type {SessionLine[]} */ const unreachableOnes = [];
  for (const s of lines || []) (lineState(s) === 'injoignable' ? unreachableOnes : reachable).push(s);
  return { joignables: reachable, injoignables: unreachableOnes };
}

/**
 * The summary line of open sessions: how many, listening, mid-turn (according to the
 * measure), unreachable, and the highest context among the reachable ones (`{nom,
 * pourcentage}` or null). @param {SessionLine[]|null|undefined} lines
 */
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
 * The first `max` threads, and how many remain ("+2" on phones).
 * @template T @param {T[]|null|undefined} threads @param {number} max @returns {{visibles: T[], reste: number}}
 */
export function shortenedThreads(threads, max) {
  const l = threads || [];
  return { visibles: l.slice(0, max), reste: Math.max(0, l.length - max) };
}

const MACHINE_PREFIX = '/sessions/machine/';

/**
 * The link from Machines to Sessions, filtered on a machine (a real path, no longer a
 * fragment). @param {string} machineName @returns {string}
 */
export function machineSessionsPath(machineName) {
  return MACHINE_PREFIX + encodeURIComponent(machineName);
}

/**
 * The machine of the filter, read from the path (`/sessions/machine/<name>`), or null.
 * @param {string|null|undefined} filePath @returns {string|null}
 */
export function machineFromPath(filePath) {
  const h = String(filePath || '');
  if (!h.startsWith(MACHINE_PREFIX)) return null;
  const raw = h.slice(MACHINE_PREFIX.length);
  if (!raw) return null;
  try { return decodeURIComponent(raw); } catch (e) { return raw; }
}

/**
 * The "End" column is gone: only the exception remains, as a tag: a session that "end" would
 * close in Odea without stopping a process. @param {string|null|undefined} mode @returns {string|null}
 */
export function endException(mode) {
  return mode === 'odea_only' ? tp('ss.end_odea_only') : null;
}

// -- grouping per machine, "Select all", folds ---------------------------------------------

/**
 * The sessions filed by machine (`machine`), machines in alphabetical order, "no machine"
 * last, order received kept within each group: `[{cle, titre, lignes}]`. The key
 * (`poste:<name>`) is that of the memory of folded groups. @param {SessionLine[]|null|undefined} lines
 */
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

/**
 * Files by machine only from two machines on: with one (or one machine's filter), the list
 * stays flat. @param {SessionLine[]|null|undefined} lines @returns {boolean}
 */
export function regroup(lines) {
  return new Set((lines || []).map((s) => s.machine || '')).size > 1;
}

/**
 * The state of a "select all" box on `lignes`: among the checkable sessions (`cochable(s)`),
 * how many already are; `etat`: aucune, partielle (indeterminate box) or toutes.
 * @param {SessionLine[]|null|undefined} lines @param {Set<number>} selected @param {(s: SessionLine) => boolean} checkable
 */
export function selectionState(lines, selected, checkable) {
  const checkables = (lines || []).filter(checkable);
  const checkedOnes = checkables.filter((s) => selected.has(s.id)).length;
  return { cochables: checkables.length, cochees: checkedOnes,
    etat: !checkedOnes ? 'aucune' : checkedOnes === checkables.length ? 'toutes' : 'partielle' };
}

/**
 * The selection after a click on the box of `lignes`: everything checked → uncheck these
 * sessions; otherwise check all checkable ones. The rest of the selection (other groups,
 * other tab) is untouched; a copy.
 * @param {SessionLine[]|null|undefined} lines @param {Set<number>} selected @param {(s: SessionLine) => boolean} checkable @returns {Set<number>}
 */
export function toggleSelection(lines, selected, checkable) {
  const after = new Set(selected);
  const checkables = (lines || []).filter(checkable);
  const allOnes = checkables.length > 0 && checkables.every((s) => selected.has(s.id));
  for (const s of checkables) { if (allOnes) after.delete(s.id); else after.add(s.id); }
  return after;
}

/**
 * The folded groups, read from the browser (a JSON array of keys); anything that is not one
 * gives an empty set. @param {string|null|undefined} text @returns {Set<string>}
 */
export function readFolds(text) {
  try {
    // JSON.parse converts its argument to a string anyway: `null` and `undefined` read as text.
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

// -- filter by context size --------------------------------------------

/** The thresholds one can filter on, in percent of the context window. */
const CONTEXT_THRESHOLDS = [50, 75];

// -- cumulative tokens, estimated API cost, account and period: sessions-usage-pure.js,
// re-exported here for the screens and tests that know the Sessions modules through this one.

const NO_ACCOUNT = 'no-account';

/**
 * The dimensions of the filter bar (filter-bar-pure.js), for the open sessions or the ended
 * ones. `names`: `{ tool, model, baseModel, end }`, the words of the interface. The context is
 * a set of thresholds: a session at 80 % holds both, so the lowest one chosen wins. The
 * period is cumulative likewise: a session from this morning holds "24h", "7d" and "30d".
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

/**
 * The machine filter, as the address moves from machine `before` to `now` (names or null):
 * arriving on a machine chooses it alone; leaving its address lifts the choice it had set,
 * and no other. @param {string[]|null|undefined} held @param {string|null|undefined} before @param {string|null|undefined} now @returns {string[]}
 */
export function machineFilter(held, before, now) {
  if (before === now) return held || [];
  if (now) return [now];
  return held && held.length === 1 && held[0] === before ? [] : held || [];
}

// -- Sessions v2, arranged by what there is to do -----------------------------
//
// Three columns for the open ones (the user's rule):
// - Working: the single "working" rule (`travaille` of activity-pure.js: a turn in progress,
//   or a message less than 3 min old); never to clean up;
// - To clean up: nobody needs it any more: unreachable (nothing wakes it), otherwise without
//   an open thread;
// - On standby: the rest, filed by repository. A session that is silent in an open thread is
//   on standby: the rule of silent ones stays with "For You", to follow up.
// "Working" is filed by the thread where the session writes: `recent` of GET
// /api/v3/ui/overview (messages of the last `recent_min` minutes, per thread and per thread ×
// session pair).

/** @param {SessionLine|null|undefined} s @returns {boolean} */
const inTurn = (s) => !!(s && s.metrics && s.metrics.in_turn);

/**
 * Why an open session, which is not working, is to be cleaned up: `injoignable`, `sans_fil`,
 * or null. @param {SessionLine} s @returns {string|null}
 */
function cleanCause(s) {
  if (lineState(s) === 'injoignable') return 'injoignable';
  if (s.no_open_thread) return 'sans_fil';
  return null;
}

/**
 * The single rule (`travaille`) read on a Sessions row, when the response of GET
 * activity is missing: mid-turn or busy, or last message (`last_activity` of source
 * `message`) less than 3 min old. @param {SessionLine} s @param {number} now
 */
function workingLine(s, now) {
  /** @type {{source?: string, at?: string|null}} */
  const da = (s && s.last_activity) || {};
  return working({ in_turn: inTurn(s) || lineState(s) === 'occupee',
    last_message_at: da.source === 'message' ? da.at : null }, now);
}

/** @type {Record<string, number>} */
const REASON_ORDER = { injoignable: 0, sans_fil: 1 };

/**
 * The open ones filed in three columns, order received kept in each (To clean up: by reason,
 * unreachable first): `{nettoyer: [{s, raison}], travail: [s], veille: [s]}`. `travaillent`
 * (ids, `travaillent()` of activity.js) decides the Working column; without it,
 * `workingLine`. `etats` (id → state known from the connector): a session that waits (for
 * a permission, an answer) without working stays on standby, never to clean up. Working
 * first: a session that works is never to clean up, even without a thread (spawned, not yet
 * entered; terminal). @param {SessionLine[]|null|undefined} lines @param {number} now
 * @param {Set<number>|null} [workingOnes] @param {Map<number, string>|null} [states] @returns {Filing}
 */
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

/**
 * The displayed state of an open one: `tour` (mid-turn according to the measure) before the
 * three of `lineState`. @param {SessionLine|null|undefined} s @returns {string}
 */
export function shownState(s) {
  const e = lineState(s);
  if (e === 'sans_reponse') return e;
  return e !== 'injoignable' && inTurn(s) ? 'tour' : e;
}

/** @param {SessionLine|null|undefined} s */
const threadsOf = (s) => ((s && s.threads && s.threads.open) || []).filter((f) => f.participating);

/**
 * "At work", filed by the thread where each session writes: among its open threads, the one
 * where it has written most in the last minutes (`recent` of the pair), then the hottest,
 * then the most recently active; without a thread known from the overview, its first open
 * thread. Groups: the hottest (`recent` of the thread) on top, then the most recent.
 * `threads`: `window.threads` of GET /api/v3/ui/overview (absent: no heat). Returns `[{fil: {id,
 * subject} | null, recents, sessions}]`. @param {SessionLine[]|null|undefined} sessions @param {OverviewThread[]|null|undefined} threadList @returns {ThreadGroup[]}
 */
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

/**
 * "At work" as one card per session, without grouping, in the order of `groupByThread`:
 * `[{s, fil}]`. @param {ThreadGroup[]|null|undefined} groups @returns {Array<{s: SessionLine, fil: ThreadRef|null}>}
 */
export function flattenByThread(groups) {
  return (groups || []).flatMap((g) => g.sessions.map((s) => ({ s, fil: g.fil })));
}

/**
 * "On standby", filed by repository: the most populated first, then alphabetical order, "no
 * repository" last; order received in each group. `[{depot | null, sessions}]`.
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
 * How many sessions per machine: `[{machine, n}]`, the most populated first.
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
 * Search, in the browser: each word must be found in the name, code, repository, machine,
 * model or subject of an open thread (case and accents ignored). A copy, order kept.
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

/**
 * The palette slots of repositories (`repo → color_slot`), read in the sessions of GET
 * /api/v3/ui/overview: the Network color, never invented.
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
 * The free colors of repositories (`repo → color_hex`, which wins over the slot), read
 * likewise; a repository without a free color is not there.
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

/**
 * The real effect of "End the selection", said before acting: `modes`, the end mode of each
 * chosen session (`endEffect(s).mode`). @param {string[]|null|undefined} modes @returns {string}
 */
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

/**
 * The "End the N" button of the To clean up group (phones): N counts those whose end can
 * leave (`modes`: the `endEffect(s).mode` of the group); with none, the button is disabled
 * and says so. @param {string[]|null|undefined} modes @returns {{n: number, libelle: string, desactive: boolean}}
 */
export function cleanButton(modes) {
  const n = (modes || []).filter((m) => m === 'process' || m === 'odea_only').length;
  if (!n) return { n, libelle: tp('ss.none_endable'), desactive: true };
  return { n, libelle: n === 1 ? tp('ss.end_one') : tp('ss.end_many', { n }), desactive: false };
}

/**
 * The first `max` of a column, unless unfolded: `{visibles, reste}`.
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
 * Translated label for a closed-list `end_reason` code; `detached`, null, and unknown
 * values fall back to the generic "ended" label.
 * @param {string | null | undefined} reason
 * @returns {string}
 */
export const endLabel = (reason) => {
  const key = typeof reason === 'string' && Object.hasOwn(END_KEYS, reason) ? END_KEYS[reason] : 'ss.fin_ended';
  return tp(key);
};
