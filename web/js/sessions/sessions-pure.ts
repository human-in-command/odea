import { tn, tp } from '../i18n/i18n-pure.ts';
import { compareText } from '../core/formats-pure.ts';
import { isHibernatedSession } from './warm-hibernate-pure.ts';
import { isHandingOverSession } from './handoff-pure.ts';
import { contextPercent as pct } from './sessions-gauges-pure.ts';
import type { SessionLine } from './session-row-pure.ts';
import type { UiOverviewThread } from '../../../tests/front/types/api.generated.js';
export * from './session-row-pure.ts';

export {
  GAUGE_THRESHOLD, ALERT_THRESHOLD, ringLevel, maxText, measureState,
  contextText, contextTitle, contextTooLarge, contextAlerts,
} from './sessions-gauges-pure.ts';

export {
  sessionAccountKey, sessionEstimatedCost, sessionUsageTokens, sessionUsageText, sessionUsageTitle, usageCostText, usageTokensText,
} from './sessions-usage-pure.ts';

export type OverviewSession = {repo?: string|null, color_slot?: number|null, color_hex?: string|null};
export type OverviewThread = UiOverviewThread;
export type ThreadRef = {id: number, subject?: string|null};
export type ThreadGroup = {fil: ThreadRef|null, recents: number, sessions: SessionLine[]};
export type IndexedOverviewThread = {thread: OverviewThread, lastActivity: number};
export type SessionsRenderSignatureInput = {
  data: unknown;
  overviewWindow: {threads?: unknown, sessions?: unknown}|null|undefined;
  ended: boolean;
  endedPage: number;
  view: string;
  sortBy: string;
  search: string;
  stateShown: string;
  focused: number|null;
  pathMachine: string|null;
  selected: Iterable<number>;
  requested: Iterable<number>;
  stripId: number;
  phone: boolean;
  lang: string;
  restTexts?: Array<[number, string|null]>;
  dayKey?: string;
};

export function displayName(roleName: string|null|undefined, code: string|null|undefined, repo: string|null|undefined): string|null {
  if (roleName) return roleName;
  if (!code) return null;
  return repo && repo !== 'aucun' ? `${repo} · ${code}` : code;
}

export function lineState(s: SessionLine|null|undefined): string {
  if (!s || s.ended_at || isHibernatedSession(s)) return 'injoignable';
  // Keep will_not_answer distinct from unreachable (which means no response) (#895).
  if (s.state === 'will_not_answer') return 'sans_reponse';
  if (s.state === 'listening') return 'ecoute';
  if (s.state === 'busy') return 'occupee';
  return 'injoignable';
}

export function shortenedThreads<T>(threads: T[]|null|undefined, max: number): {visibles: T[], reste: number} {
  const l = threads || [];
  return { visibles: l.slice(0, max), reste: Math.max(0, l.length - max) };
}

const MACHINE_PREFIX = '/sessions/machine/';

export function machineSessionsPath(machineName: string): string {
  return MACHINE_PREFIX + encodeURIComponent(machineName);
}

export function machineFromPath(filePath: string|null|undefined): string|null {
  const h = String(filePath || '');
  if (!h.startsWith(MACHINE_PREFIX)) return null;
  const raw = h.slice(MACHINE_PREFIX.length);
  if (!raw) return null;
  try { return decodeURIComponent(raw); } catch (e) { return raw; }
}

export function endException(mode: string|null|undefined): string|null {
  return mode === 'odea_only' ? tp('ss.end_odea_only') : null;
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

const inTurn = (s: SessionLine|null|undefined): boolean => !!(s && s.metrics && s.metrics.in_turn);

export function shownState(s: SessionLine|null|undefined): string {
  const e = lineState(s);
  if (e === 'sans_reponse') return e;
  if (e !== 'injoignable' && isHandingOverSession(s)) return 'passation';
  return e === 'occupee' && inTurn(s) ? 'tour' : e;
}

const threadsOf = (s: SessionLine|null|undefined) => ((s && s.threads && s.threads.open) || []).filter((f) => f.participating);

export function indexOverviewThreads(threadList: OverviewThread[]|null|undefined): Map<number, IndexedOverviewThread> {
  const byId: Map<number, IndexedOverviewThread> = new Map();
  for (const thread of threadList || []) {
    byId.set(thread.id, { thread, lastActivity: Date.parse(thread.last_activity_at || '') || 0 });
  }
  return byId;
}

export function resolveSessionThread(
  s: SessionLine|null|undefined,
  threadIndex: Map<number, IndexedOverviewThread>,
): ThreadRef|null {
  const threads = threadsOf(s);
  let chosen: ThreadRef|null = null;
  let key: [number, number, number]|null = null;
  for (const f of threads) {
    const entry = threadIndex.get(f.id);
    if (!entry) continue;
    const t = entry.thread;
    const pair = (t.sessions || []).find((x) => (x.session_id ? x.session_id === s?.id : x.code === s?.code));
    const k: [number, number, number] = [pair ? pair.recent || 0 : 0, t.recent || 0, entry.lastActivity];
    if (!key || k[0] > key[0] || (k[0] === key[0] && (k[1] > key[1] || (k[1] === key[1] && k[2] > key[2])))) {
      key = k;
      chosen = f;
    }
  }
  return chosen || threads[0] || null;
}

export function groupByThread(sessions: SessionLine[]|null|undefined, threadList: OverviewThread[]|null|undefined): ThreadGroup[] {
  const byId = indexOverviewThreads(threadList);
  const groups: Map<number|null, ThreadGroup & {lastActivity: number}> = new Map();
  for (const s of sessions || []) {
    const chosen = resolveSessionThread(s, byId);
    const id = chosen ? chosen.id : null;
    let group = groups.get(id);
    if (!group) {
      const entry = id != null ? byId.get(id) : null;
      group = { fil: chosen ? { id: chosen.id, subject: chosen.subject } : null,
        recents: entry ? entry.thread.recent || 0 : 0, lastActivity: entry ? entry.lastActivity : 0, sessions: [] };
      groups.set(id, group);
    }
    group.sessions.push(s);
  }
  return [...groups.values()]
    .sort((a, b) => Number(a.fil === null) - Number(b.fil === null) || b.recents - a.recents || b.lastActivity - a.lastActivity)
    .map(({ fil: thread, recents: recentOnes, sessions: l }) => ({ fil: thread, recents: recentOnes, sessions: l }));
}

export function sessionsRenderSignature(input: SessionsRenderSignatureInput): string {
  const selectedIds = [...input.selected].sort((a, b) => a - b);
  const requestedIds = [...input.requested].sort((a, b) => a - b);
  return JSON.stringify({
    data: input.data,
    overviewThreads: input.overviewWindow?.threads ?? null,
    overviewSessions: input.overviewWindow?.sessions ?? null,
    ended: input.ended,
    endedPage: input.endedPage,
    view: input.view,
    sortBy: input.sortBy,
    search: input.search,
    stateShown: input.stateShown,
    focused: input.focused,
    pathMachine: input.pathMachine,
    selected: selectedIds,
    requested: requestedIds,
    stripId: input.stripId,
    phone: input.phone,
    lang: input.lang,
    restTexts: input.restTexts ?? null,
    dayKey: input.dayKey ?? null,
  });
}

const flat = (t: unknown): string => String(t || '').normalize('NFD').replace(/[\u0300-\u036f]/g, '').toLowerCase();

export function searchSessions(lines: SessionLine[]|null|undefined, q: string|null|undefined,
  labels?: (s: SessionLine) => Array<string|null|undefined>): SessionLine[] {
  const words = flat(q).split(/\s+/).filter(Boolean);
  const l = [...(lines || [])];
  if (!words.length) return l;
  return l.filter((s) => {
    const text = flat([displayName(s.role, s.code, s.repo), s.display_name, s.code, s.repo, s.machine, s.model,
      s.tool, s.agent_type, s.account_label, s.provider, ...(labels ? labels(s) : []),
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

export function selectionEffect(modes: string[]|null|undefined): string {
  const n: Record<string, number> = { process: 0, odea_only: 0, requested: 0, none: 0 };
  for (const m of modes || []) n[m in n ? m : 'none'] += 1;
  return [
    n.process ? tn('ss.eff_proc', n.process) : null,
    n.odea_only ? tn('ss.eff_agora', n.odea_only) : null,
    n.requested ? tn('ss.eff_req', n.requested) : null,
    n.none ? tn('ss.eff_cant', n.none) : null,
  ].filter(Boolean).join(' · ');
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
