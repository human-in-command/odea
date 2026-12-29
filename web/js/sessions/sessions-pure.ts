import { tn, tp } from '../i18n/i18n-pure.ts';
import { compareText } from '../core/formats-pure.ts';
import { isHibernatedSession } from './warm-hibernate-pure.ts';
import { isHandingOverSession } from './handoff-pure.ts';
import { contextPercent as pct } from './sessions-gauges-pure.ts';
import { SESSION_PERIODS, sessionAccountKey, sessionEstimatedCost, sessionPeriods,
  sessionUsageTokens } from './sessions-usage-pure.ts';
import type { SessionLine } from './session-row-pure.ts';
import type { UiOverviewThread } from '../../../tests/front/types/api.generated.js';
export * from './session-row-pure.ts';

export {
  GAUGE_THRESHOLD, ALERT_THRESHOLD, ringLevel, maxText, measureState,
  contextText, contextTitle, workGauge, contextGauge, contextTooLarge, contextAlerts,
} from './sessions-gauges-pure.ts';

export {
  SESSION_PERIODS, sessionAccountKey, sessionEstimatedCost, sessionPeriods,
  sessionUsageTokens, sessionUsageText, sessionUsageTitle, usageCostText, usageTokensText,
} from './sessions-usage-pure.ts';

/** A session of GET /api/v3/ui/overview: its repository and its palette slot or colour. */ export type OverviewSession = {repo?: string|null, color_slot?: number|null, color_hex?: string|null};
/** A thread of GET /api/v3/ui/overview, as generated. */ export type OverviewThread = UiOverviewThread;
export type ThreadRef = {id: number, subject?: string|null};
/** A group of "At work": its thread (null without one), its heat, its sessions. */ export type ThreadGroup = {fil: ThreadRef|null, recents: number, sessions: SessionLine[]};
/** The three columns of the open sessions. */ export type Filing = {nettoyer: Array<{s: SessionLine, raison: string}>, travail: SessionLine[], veille: SessionLine[]};
/** One dimension of the filter bar: the value(s) of a session (`of`), and its words (`name`). */ export type SessionDim = {key: string, label: string, of: (s: SessionLine) => string|string[]|null, name: (value: string) => string};
/** The words of the filter bar's values. */ export type DimNames = {tool: (value: string) => string, model: (value: string) => string, baseModel: (value: string|null) => string, end: (value: string|null) => string};

// Single shared formatter; include repo with random code unless repo is absent/'aucun'.
export function displayName(roleName: string|null|undefined, code: string|null|undefined, repo: string|null|undefined): string|null {
  if (roleName) return roleName;
  if (!code) return null;
  return repo && repo !== 'aucun' ? `${repo} · ${code}` : code;
}

const NO_MACHINE = 'sans poste';
const NO_REPO = 'aucun';

export function lineState(s: SessionLine|null|undefined): string {
  if (!s || s.ended_at || isHibernatedSession(s)) return 'injoignable';
  // Keep will_not_answer distinct from unreachable (which means no response) (#895).
  if (s.state === 'will_not_answer') return 'sans_reponse';
  if (s.state === 'listening') return 'ecoute';
  if (s.state === 'busy') return 'occupee';
  return 'injoignable';
}

export function sortSessions(lines: SessionLine[]|null|undefined, key: string): SessionLine[] {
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

export function groupOpen(lines: SessionLine[]|null|undefined): {joignables: SessionLine[], injoignables: SessionLine[]} {
  const reachable: SessionLine[] = [];
  const unreachableOnes: SessionLine[] = [];
  for (const s of lines || []) (lineState(s) === 'injoignable' ? unreachableOnes : reachable).push(s);
  return { joignables: reachable, injoignables: unreachableOnes };
}

/** Open-session summary. */ export function openSummary(lines: SessionLine[]|null|undefined) {
  const openOnes = (lines || []).filter((s) => !s.ended_at && !isHibernatedSession(s));
  let highest: {nom: string, pourcentage: number}|null = null;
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
    midTurn: openOnes.filter((s) => lineState(s) === 'occupee' && inTurn(s)).length,
    injoignables: openOnes.filter((s) => lineState(s) === 'injoignable').length,
    plusHaut: highest,
  };
}

export function shortenedThreads<T>(threads: T[]|null|undefined, max: number): {visibles: T[], reste: number} {
  const l = threads || [];
  return { visibles: l.slice(0, max), reste: Math.max(0, l.length - max) };
}

const MACHINE_PREFIX = '/sessions/machine/';

/** Machine route path. */ export function machineSessionsPath(machineName: string): string {
  return MACHINE_PREFIX + encodeURIComponent(machineName);
}

export function machineFromPath(filePath: string|null|undefined): string|null {
  const h = String(filePath || '');
  if (!h.startsWith(MACHINE_PREFIX)) return null;
  const raw = h.slice(MACHINE_PREFIX.length);
  if (!raw) return null;
  try { return decodeURIComponent(raw); } catch (e) { return raw; }
}

/** End-in-Odea-only tag. */ export function endException(mode: string|null|undefined): string|null {
  return mode === 'odea_only' ? tp('ss.end_odea_only') : null;
}

/** Group open sessions by machine. */ export function groupByMachine(lines: SessionLine[]|null|undefined) {
  const byHost: Map<string, SessionLine[]> = new Map();
  for (const s of lines || []) {
    const machineEntry = s.machine || '';
    const list = byHost.get(machineEntry) || [];
    list.push(s);
    byHost.set(machineEntry, list);
  }
  return [...byHost.entries()]
    .sort(([a], [b]) => Number(a === '') - Number(b === '') || compareText(a, b))
    .map(([machineEntry, l]) => ({ cle: `poste:${machineEntry}`, titre: machineEntry || tp('ss.no_host'), lignes: l }));
}

// Group by machine only when >= 2 machines exist so single-host views stay flat.
/** True with >= 2 machines. */ export function regroup(lines: SessionLine[]|null|undefined): boolean {
  return new Set((lines || []).map((s) => s.machine || '')).size > 1;
}

export function selectionState(lines: SessionLine[]|null|undefined, selected: Set<number>, checkable: (s: SessionLine) => boolean) {
  const checkables = (lines || []).filter(checkable);
  const checkedOnes = checkables.filter((s) => selected.has(s.id)).length;
  return { cochables: checkables.length, cochees: checkedOnes,
    etat: !checkedOnes ? 'aucune' : checkedOnes === checkables.length ? 'toutes' : 'partielle' };
}

export function toggleSelection(lines: SessionLine[]|null|undefined, selected: Set<number>, checkable: (s: SessionLine) => boolean): Set<number> {
  const after = new Set(selected);
  const checkables = (lines || []).filter(checkable);
  const allOnes = checkables.length > 0 && checkables.every((s) => selected.has(s.id));
  for (const s of checkables) { if (allOnes) after.delete(s.id); else after.add(s.id); }
  return after;
}

/** Stored folded group keys. */ export function readFolds(text: string|null|undefined): Set<string> {
  try {
    // JSON.parse coerces non-strings; String() keeps null/undefined handled as invalid JSON.
    const v = JSON.parse(String(text));
    return new Set(Array.isArray(v) ? v.filter((x) => typeof x === 'string') : []);
  } catch (e) { return new Set(); }
}

/** The folded groups, ready to be stored (stable order). */ export function writtenFolds(folded: Set<string>): string { return JSON.stringify([...folded].sort()); }

/** The folds after a group is opened or folded; a copy. */ export function withFold(folded: Set<string>, key: string, opened: boolean): Set<string> {
  const after = new Set(folded);
  if (opened) after.delete(key); else after.add(key);
  return after;
}

/** A group is open while it has not been folded. */ export function isOpen(folded: Set<string>, key: string): boolean { return !folded.has(key); }

const CONTEXT_THRESHOLDS = [50, 75];

const NO_ACCOUNT = 'no-account';

// Context and period buckets are cumulative (>=50% also matches >=75%, 24h<=7d<=30d).
export function sessionDims(ended: boolean, names: DimNames, nowMs: number = Date.now()): SessionDim[] {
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
/** Machine filter update. */ export function machineFilter(held: string[]|null|undefined, before: string|null|undefined, now: string|null|undefined): string[] {
  if (before === now) return held || [];
  if (now) return [now];
  return held && held.length === 1 && held[0] === before ? [] : held || [];
}

const inTurn = (s: SessionLine|null|undefined): boolean => !!(s && s.metrics && s.metrics.in_turn);

/** Cleanup cause. */ function cleanCause(s: SessionLine): string|null {
  if (lineState(s) === 'injoignable') return 'injoignable';
  if (s.no_open_thread) return 'sans_fil';
  return null;
}


const REASON_ORDER: Record<string, number> = { injoignable: 0, sans_fil: 1 };

// Waiting sessions stay on standby (never cleanup); working beats missing open thread.
/** Open sessions filed into columns. */ export function arrangeSessions(lines: SessionLine[]|null|undefined, now: number, workingOnes: Set<number>|null = null, states: Map<number, string>|null = null): Filing {
  const clean: Array<{s: SessionLine, raison: string}> = [];
  const deck: SessionLine[] = [];
  const eve: SessionLine[] = [];
  for (const s of lines || []) {
    if (s.ended_at || isHibernatedSession(s)) continue;
    const atWork = workingOnes ? workingOnes.has(s.id) : lineState(s) === 'occupee';
    const waits = !!states && states.get(s.id) === 'waiting';
    const cause = atWork || waits ? null : cleanCause(s);
    if (atWork) deck.push(s);
    else if (cause) clean.push({ s, raison: cause });
    else eve.push(s);
  }
  clean.sort((a, b) => REASON_ORDER[a.raison] - REASON_ORDER[b.raison]);
  return { nettoyer: clean, travail: deck, veille: eve };
}

/** Displayed state with mid-turn precedence. */ export function shownState(s: SessionLine|null|undefined): string {
  const e = lineState(s);
  if (e === 'sans_reponse') return e;
  if (e !== 'injoignable' && isHandingOverSession(s)) return 'passation';
  return e === 'occupee' && inTurn(s) ? 'tour' : e;
}

const threadsOf = (s: SessionLine|null|undefined) => ((s && s.threads && s.threads.open) || []).filter((f) => f.participating);

/** At-work sessions grouped by thread. */ export function groupByThread(sessions: SessionLine[]|null|undefined, threadList: OverviewThread[]|null|undefined): ThreadGroup[] {
  const byId: Map<number, OverviewThread> = new Map();
  for (const t of threadList || []) byId.set(t.id, t);
  const groups: Map<number|null, ThreadGroup & {lastActivity: number}> = new Map();
  for (const s of sessions || []) {
    const threads = threadsOf(s);
    let chosen: ThreadRef|null = null;
    let key: number[]|null = null;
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

/** Flattened at-work sessions in thread order. */ export function flattenByThread(groups: ThreadGroup[]|null|undefined): Array<{s: SessionLine, fil: ThreadRef|null}> {
  return (groups || []).flatMap((g) => g.sessions.map((s) => ({ s, fil: g.fil })));
}

export function groupByRepo(sessions: SessionLine[]|null|undefined): Array<{depot: string|null, sessions: SessionLine[]}> {
  const g: Map<string|null, SessionLine[]> = new Map();
  for (const s of sessions || []) {
    const d = s.repo && s.repo !== 'aucun' ? s.repo : null;
    const list = g.get(d) || [];
    list.push(s);
    g.set(d, list);
  }
  return [...g.entries()]
    .sort(([a, la], [b, lb]) => Number(a === null) - Number(b === null) || lb.length - la.length
      || compareText(a, b))
    .map(([repo, l]) => ({ depot: repo, sessions: l }));
}

/** How many sessions are in each column, and in all. */ export function filedCounts(filing: Filing) {
  const n = { nettoyer: filing.nettoyer.length, travail: filing.travail.length, veille: filing.veille.length };
  return { '': n.nettoyer + n.travail + n.veille, ...n };
}

export function countMachines(lines: SessionLine[]|null|undefined): Array<{machine: string, n: number}> {
  const g: Map<string, number> = new Map();
  for (const s of lines || []) {
    const m = s.machine || '';
    g.set(m, (g.get(m) || 0) + 1);
  }
  return [...g.entries()].sort(([a, x], [b, y]) => y - x || compareText(a, b))
    .map(([machineName, n]) => ({ machine: machineName, n }));
}

const flat = (t: unknown): string => String(t || '').normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase();

export function searchSessions(lines: SessionLine[]|null|undefined, q: string|null|undefined): SessionLine[] {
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
export function repoSlots(ovSessions: OverviewSession[]|null|undefined): Map<string, number> {
  const m: Map<string, number> = new Map();
  for (const s of ovSessions || []) {
    if (s.repo && typeof s.color_slot === 'number' && Number.isInteger(s.color_slot) && !m.has(s.repo)) m.set(s.repo, s.color_slot);
  }
  return m;
}

export function repoColors(ovSessions: OverviewSession[]|null|undefined): Map<string, string> {
  const m: Map<string, string> = new Map();
  for (const s of ovSessions || []) {
    const c = typeof s.color_hex === 'string' && /^#[0-9a-f]{6}$/i.test(s.color_hex) ? s.color_hex.toLowerCase() : null;
    if (s.repo && c && !m.has(s.repo)) m.set(s.repo, c);
  }
  return m;
}

/** Selection end effect summary. */ export function selectionEffect(modes: string[]|null|undefined): string {
  const n: Record<string, number> = { process: 0, odea_only: 0, requested: 0, none: 0 };
  for (const m of modes || []) n[m in n ? m : 'none'] += 1;
  return [
    n.process ? tn('ss.eff_proc', n.process) : null,
    n.odea_only ? tn('ss.eff_agora', n.odea_only) : null,
    n.requested ? tn('ss.eff_req', n.requested) : null,
    n.none ? tn('ss.eff_cant', n.none) : null,
  ].filter(Boolean).join(' · ');
}

/** Cleanup group button state. */ export function cleanButton(modes: string[]|null|undefined): {n: number, libelle: string, desactive: boolean} {
  const n = (modes || []).filter((m) => m === 'process' || m === 'odea_only').length;
  if (!n) return { n, libelle: tp('ss.none_endable'), desactive: true };
  return { n, libelle: n === 1 ? tp('ss.end_one') : tp('ss.end_many', { n }), desactive: false };
}

export function limitTo<T>(lines: T[]|null|undefined, max: number, expanded: boolean): {visibles: T[], reste: number} {
  const l = lines || [];
  return expanded || l.length <= max + 1 ? { visibles: l, reste: 0 }
    : { visibles: l.slice(0, max), reste: l.length - max };
}

export const END_KEYS: Record<string, string> = {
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

export const endLabel = (reason: string | null | undefined): string => {
  const key = typeof reason === 'string' && Object.hasOwn(END_KEYS, reason) ? END_KEYS[reason] : 'ss.fin_ended';
  return tp(key);
};
