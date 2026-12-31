import type {
  UiOverviewSession as OverviewSession,
  UiHistoryLife as HistoryLife,
  SessionActivityHistorySessionJSON as ActivitySession,
} from '../../../tests/front/types/api.generated.js';
import { formerCodes, lineKey, refKey, relayKeys, successorKey } from '../sessions/session-relays-pure.ts';
import type { LifeKey } from '../sessions/session-relays-pure.ts';

export type Axis = { startMs: number; endMs: number; nowMs: number; stepMs: number; count: number };
export type Message = { id: number; atMs: number; thread: number; author: string | null; human: boolean; readers: string[]; authorNumber?: number; readerNumbers?: number[] };
export interface Facts {
  sessions: OverviewSession[];
  activity: ActivitySession[];
  activityStepMs: number;
  messages: Message[];
  lives: Map<LifeKey, HistoryLife>;
  coveredFromMs: number;
}
export type Handoff = { atMs: number; code: string; number?: number };
export interface Project {
  key: string;
  slot: number;
  hex: string | null;
  value: Float64Array;
  total: number;
  messages: number;
  sessions: number;
  humanSteps: number[];
  handoffs: Handoff[];
  active: boolean;
}
export type Pulse = { step: number; atMs: number; count: number; projects: string[] };
export type Bridge = { thread: number; from: string; to: string; atMs: number; count: number };
export type Alone = { startMs: number; endMs: number; messages: number };
export type Totals = { messages: number; human: number; handoffs: number; threads: number; unplaced: number };
export type Score = { axis: Axis; projects: Project[]; pulses: Pulse[]; bridges: Bridge[]; alone: Alone[]; totals: Totals };
export type Span = { startMs: number; endMs: number };
export interface Lineage {
  id: string;
  sessionId: number;
  label: string;
  parent: string | null;
  depth: number;
  spans: Span[];
  value: Float64Array;
  humanAt: number[];
  handoffs: Handoff[];
}
export type Exchange = { thread: number; from: string; to: string; count: number };

const HOUR_MS = 3600000;
const MINUTE_MS = 60000;

export const WINDOW_HOURS = Object.freeze([6, 24, 168]);
const STEP_MINUTES = ({ 6: 5, 24: 10, 168: 60 } as Record<number, number>);
export const MESSAGE_SECONDS = 30;
export const ALONE_MS = 3 * HOUR_MS;
const IDLE_SHARE = 0.01;
const LATELY_MS = HOUR_MS;



export function axisOf(hours: number, nowMs: number): Axis {
  const stepMs = (STEP_MINUTES[hours] || 10) * MINUTE_MS;
  const count = Math.round((hours * HOUR_MS) / stepMs);
  const endMs = Math.ceil((nowMs + 1) / stepMs) * stepMs;
  return { startMs: endMs - count * stepMs, endMs, nowMs, stepMs, count };
}

export function stepAt(axis: Axis, atMs: number): number {
  if (!(atMs >= axis.startMs && atMs < axis.endMs)) return -1;
  return Math.floor((atMs - axis.startMs) / axis.stepMs);
}

function timeOf(text: string | null | undefined): number | null {
  const t = text ? Date.parse(text) : NaN;
  return Number.isFinite(t) ? t : null;
}

export type HeadOf = (number: number | null | undefined, code: string | null | undefined) => string | undefined;

const isEnded = (s: OverviewSession) => Boolean(s.ended_at) || s.state === 'ended';
const byRank = (one: OverviewSession, other: OverviewSession) =>
  (Number(isEnded(other)) - Number(isEnded(one))) || (one.session_id || 0) - (other.session_id || 0);

export function lineageIndex(sessions: OverviewSession[]): { heads: Map<string, OverviewSession>, headOf: HeadOf } {
  const entries: Map<string, OverviewSession> = new Map();
  const mine = sessions.filter((s) => s.is_mine !== false).sort(byRank);
  for (const s of mine) entries.set(lineKey(s), s);
  const after: Map<string, string> = new Map();
  for (const s of mine) {
    const formers = s.handoff_session_ids
      ? s.handoff_session_ids.filter((n) => n !== s.session_id).map((n) => refKey(n, s.code))
      : formerCodes(s);
    for (const former of formers) if (!after.has(former)) after.set(former, lineKey(s));
  }
  const topOf = (key: string) => {
    let top = key;
    for (let hops = 0; hops <= mine.length; hops += 1) {
      const next = after.get(top) ?? after.get(entries.get(top)?.code || '');
      if (!next || next === top) break;
      top = next;
    }
    return top;
  };
  const current = [...entries].filter(([key]) => topOf(key) === key);
  const uses: Map<string, number> = new Map();
  for (const [, s] of current) uses.set(s.code, (uses.get(s.code) || 0) + 1);
  const heads: Map<string, OverviewSession> = new Map();
  const ids: Map<string, string> = new Map();
  for (const [key, s] of current) {
    const id = (uses.get(s.code) || 0) > 1 ? key : s.code;
    heads.set(id, s);
    ids.set(key, id);
  }
  const numbers: Map<string, string | undefined> = new Map();
  const codes: Map<string, string | undefined> = new Map();
  for (const key of [...after.keys(), ...entries.keys()]) numbers.set(key, ids.get(topOf(key)));
  for (const s of mine) for (const code of formerCodes(s)) codes.set(code, ids.get(topOf(lineKey(s))));
  const own = [...entries].sort((one, other) => Number(ids.has(one[0])) - Number(ids.has(other[0])));
  for (const [key, s] of own) codes.set(s.code, ids.get(topOf(key)));
  const headOf: HeadOf = (number, code) =>
    (number ? numbers.get(refKey(number, '')) : undefined) ?? (code ? codes.get(code) : undefined);
  return { heads, headOf };
}

function addWork(into: Float64Array, axis: Axis, session: ActivitySession, sliceMs: number) {
  for (const slice of session.slices || []) {
    const start = timeOf(slice.start);
    if (start === null || !(slice.working_seconds > 0)) continue;
    const end = Math.max(start + 1, Math.min(start + sliceMs, axis.nowMs));
    const first = Math.max(0, Math.floor((start - axis.startMs) / axis.stepMs));
    for (let i = first; i < axis.count; i += 1) {
      const from = axis.startMs + i * axis.stepMs;
      if (from >= end) break;
      const shared = Math.min(end, from + axis.stepMs) - Math.max(start, from);
      if (shared > 0) into[i] += slice.working_seconds * (shared / (end - start));
    }
  }
}

function toMean(seconds: Float64Array, axis: Axis) {
  const step = axis.stepMs / 1000, last = axis.count - 1;
  const elapsed = (axis.nowMs - (axis.startMs + last * axis.stepMs)) / 1000;
  for (let i = 0; i <= last; i += 1) seconds[i] /= i === last ? Math.max(step / 3, Math.min(step, elapsed)) : step;
}

function handoffsOf(lives: Map<LifeKey, HistoryLife>, axis: Axis): Handoff[] {
    const out: Handoff[] = [];
  for (const life of lives.values()) {
    const next = successorKey(life);
    if (next === null || life.succession !== 'handoff') continue;
    const at = timeOf(lives.get(next)?.started_at) ?? timeOf(life.ended_at);
    if (at !== null && stepAt(axis, at) >= 0) out.push({ atMs: at, code: life.session_code, ...(life.session_id ? { number: life.session_id } : {}) });
  }
  return out.sort((a, b) => a.atMs - b.atMs);
}

export function scoreOf(facts: Facts, axis: Axis): Score {
  const { heads, headOf } = lineageIndex(facts.sessions);
    const projects: Map<string, Project> = new Map();
  for (const s of heads.values()) {
    const key = s.repo || '';
    let p = projects.get(key);
    if (!p) {
      p = { key, slot: s.color_slot, hex: s.color_hex, value: new Float64Array(axis.count), total: 0, messages: 0,
        sessions: 0, humanSteps: [], handoffs: [], active: false };
      projects.set(key, p);
    }
  }
  const projectOfHead = (id: string | undefined) => {
    const head = heads.get(id || '');
    return head ? projects.get(head.repo || '') : undefined;
  };
  const projectOf = (code: string | null | undefined, number?: number | null) => projectOfHead(headOf(number, code));

  const present = new Set<string | undefined>();
  let unplaced = 0;
  for (const s of facts.activity) {
    const p = projectOf(s.code, s.id);
    const worked = (s.slices || []).some((x) => x.working_seconds > 0 && (timeOf(x.start) ?? 0) + facts.activityStepMs > axis.startMs);
    if (!worked) continue;
    if (!p) { unplaced += 1; continue; }
    present.add(headOf(s.id, s.code));
    addWork(p.value, axis, s, facts.activityStepMs);
  }

  const messages = facts.messages.filter((m) => stepAt(axis, m.atMs) >= 0);
  for (const m of messages) {
    const p = m.human ? undefined : projectOf(m.author, m.authorNumber);
    if (!p) continue;
    p.messages += 1;
    p.value[stepAt(axis, m.atMs)] += MESSAGE_SECONDS;
    present.add(headOf(m.authorNumber, m.author));
  }
  for (const h of handoffsOf(facts.lives, axis)) {
    const p = projectOf(h.code, h.number);
    if (p) { p.handoffs.push(h); present.add(headOf(h.number, h.code)); }
  }
  for (const id of present) {
    const p = projectOfHead(id);
    if (p) p.sessions += 1;
  }

  const keyOf = (code: string, number?: number | null) => projectOf(code, number)?.key;
  const pulses = pulsesOf(messages, axis, keyOf);
  for (const pulse of pulses) for (const key of pulse.projects) projects.get(key)?.humanSteps.push(pulse.step);
  const list = [...projects.values()];
  for (const p of list) { toMean(p.value, axis); p.total = p.value.reduce((a, b) => a + b, 0); }
  markActive(list, axis);
  list.sort((a, b) => b.total - a.total || (a.key < b.key ? -1 : 1));
  const bridges = bridgesOf(messages, keyOf);
  return { axis, projects: list, pulses, bridges, alone: aloneOf(messages, facts.coveredFromMs, axis),
    totals: { messages: messages.length, human: messages.filter((m) => m.human).length,
      handoffs: list.reduce((n, p) => n + p.handoffs.length, 0), threads: new Set(bridges.map((b) => b.thread)).size, unplaced } };
}

function markActive(projects: Project[], axis: Axis) {
  const sum = projects.reduce((n, p) => n + p.total, 0);
  const lately = Math.max(1, Math.round(LATELY_MS / axis.stepMs));
  for (const p of projects) {
    p.active = p.total > 0 && (p.total >= sum * IDLE_SHARE || p.value.subarray(-lately).some((v) => v > 0));
  }
}

type ProjectKeyOf = (code: string, number?: number | null) => string | undefined;

function pulsesOf(messages: Message[], axis: Axis, projectOf: ProjectKeyOf): Pulse[] {
    const byStep: Map<number, { count: number, projects: Set<string> }> = new Map();
  for (const m of messages) {
    if (!m.human) continue;
    const step = stepAt(axis, m.atMs);
    const pulse = byStep.get(step) || { count: 0, projects: new Set() };
    pulse.count += 1;
    for (const [rank, code] of m.readers.entries()) {
      const key = projectOf(code, m.readerNumbers?.[rank]);
      if (key !== undefined) pulse.projects.add(key);
    }
    byStep.set(step, pulse);
  }
  return [...byStep].sort((a, b) => a[0] - b[0]).map(([step, p]) => ({ step, count: p.count, projects: [...p.projects],
    atMs: axis.startMs + (step + 0.5) * axis.stepMs }));
}

function bridgesOf(messages: Message[], projectOf: ProjectKeyOf): Bridge[] {
    const out: Map<string, Bridge> = new Map();
  for (const m of messages) {
    const from = m.human || !m.author ? undefined : projectOf(m.author, m.authorNumber);
    if (from === undefined) continue;
    const reached = new Set(m.readers.map((code, rank) => projectOf(code, m.readerNumbers?.[rank])));
    for (const to of reached) {
      if (to === undefined || to === from) continue;
      const id = JSON.stringify([m.thread, ...[from, to].sort()]);
      out.set(id, { thread: m.thread, from, to, atMs: m.atMs, count: (out.get(id)?.count || 0) + 1 });
    }
  }
  return [...out.values()].sort((a, b) => b.count - a.count || b.atMs - a.atMs);
}

function aloneOf(messages: Message[], coveredFromMs: number, axis: Axis): Alone[] {
    const out: Alone[] = [];
  let from = Math.max(axis.startMs, coveredFromMs), count = 0;
    const close = (to: number) => {
    if (count > 0 && to - from >= ALONE_MS) out.push({ startMs: from, endMs: to, messages: count });
  };
  for (const m of messages) {
    if (m.atMs < from) continue;
    if (!m.human) { count += 1; continue; }
    close(m.atMs);
    from = m.atMs;
    count = 0;
  }
  close(axis.nowMs);
  return out;
}

function spansOf(head: OverviewSession, lives: Map<LifeKey, HistoryLife>, axis: Axis): Span[] {
    const out: Span[] = [];
  const keys = relayKeys(head, lives);
  for (const [rank, key] of keys.entries()) {
    const life = lives.get(key), own = rank === keys.length - 1;
    const start = timeOf(life ? life.started_at : own ? head.started_at : null);
    if (start === null) continue;
    const end = timeOf(life?.ended_at) ?? (own ? timeOf(head.ended_at) ?? (head.hibernated ? timeOf(head.hibernated_at) : null) : null);
    const span = { startMs: Math.max(start, axis.startMs), endMs: Math.min(end ?? axis.nowMs, axis.nowMs) };
    if (span.endMs > span.startMs) out.push(span);
  }
  return out.sort((a, b) => a.startMs - b.startMs);
}

export function lineagesOf(facts: Facts, axis: Axis, project: string): { rows: Lineage[], still: number } {
  const { heads, headOf } = lineageIndex(facts.sessions);
    const rows: Map<string, Lineage> = new Map();
  for (const [id, s] of heads) {
    if ((s.repo || '') !== project) continue;
    rows.set(id, { id, sessionId: s.session_id, label: s.role || s.name || s.code, parent: null, depth: 0,
      spans: spansOf(s, facts.lives, axis), value: new Float64Array(axis.count), humanAt: [], handoffs: [] });
  }
  const rowOf = (code: string | null | undefined, number?: number | null) => rows.get(headOf(number, code) || '');
  const moved = new Set();
  for (const s of facts.activity) {
    const row = rowOf(s.code, s.id);
    if (!row) continue;
    addWork(row.value, axis, s, facts.activityStepMs);
    if (row.value.some((v) => v > 0)) moved.add(row.id);
  }
  for (const m of facts.messages) {
    const step = stepAt(axis, m.atMs);
    if (step < 0) continue;
    if (m.human) {
      for (const id of new Set(m.readers.map((c, rank) => rowOf(c, m.readerNumbers?.[rank])?.id))) {
        if (id === undefined) continue;
        rows.get(id)?.humanAt.push(m.atMs);
        moved.add(id);
      }
      continue;
    }
    const row = rowOf(m.author, m.authorNumber);
    if (row) { row.value[step] += MESSAGE_SECONDS; moved.add(row.id); }
  }
  for (const h of handoffsOf(facts.lives, axis)) {
    const row = rowOf(h.code, h.number);
    if (row) { row.handoffs.push(h); moved.add(row.id); }
  }
  for (const row of rows.values()) toMean(row.value, axis);
  const launcherOf = (row: Lineage) => {
    const head = heads.get(row.id);
    const parent = rowOf(head?.launcher_code, head?.launcher_session_id);
    return parent && parent !== row ? parent : null;
  };
  return { rows: treeOf([...rows.values()].filter((r) => moved.has(r.id)), launcherOf), still: rows.size - moved.size };
}

function treeOf(shown: Lineage[], launcherOf: (row: Lineage) => Lineage | null): Lineage[] {
  const drawn = new Set(shown);
    const children: Map<Lineage | null, Lineage[]> = new Map();
  for (const row of shown) {
    const seen = new Set([row]);
    let parent = launcherOf(row);
    while (parent && !drawn.has(parent) && !seen.has(parent)) { seen.add(parent); parent = launcherOf(parent); }
    const kept = parent && drawn.has(parent) ? parent : null;
    row.parent = kept ? kept.id : null;
    children.set(kept, [...(children.get(kept) || []), row]);
  }
    const out: Lineage[] = [];
  const placed = new Set();
  const byStart = (a: Lineage, b: Lineage) =>
    (a.spans[0]?.startMs ?? Infinity) - (b.spans[0]?.startMs ?? Infinity) || (a.id < b.id ? -1 : 1);
    const place = (row: Lineage, depth: number) => {
    if (placed.has(row)) return;
    placed.add(row);
    row.depth = depth;
    out.push(row);
    for (const child of (children.get(row) || []).sort(byStart)) place(child, depth + 1);
  };
  for (const row of (children.get(null) || []).sort(byStart)) place(row, 0);
  for (const row of shown) if (!placed.has(row)) { row.parent = null; place(row, 0); }
  return out;
}

export function firstFrom(messages: Message[], atMs: number): number {
  let lo = 0, hi = messages.length;
  while (lo < hi) {
    const mid = (lo + hi) >> 1;
    if (messages[mid].atMs < atMs) lo = mid + 1; else hi = mid;
  }
  return lo;
}

export function exchangesAt(messages: Message[], axis: Axis, atMs: number, headOf: HeadOf, shown: Set<string>): Exchange[] {
  const step = stepAt(axis, atMs);
  if (step < 0) return [];
  const from = axis.startMs + step * axis.stepMs;
    const out: Map<string, Exchange> = new Map();
  for (let i = firstFrom(messages, from); i < messages.length && messages[i].atMs < from + axis.stepMs; i += 1) {
    const m = messages[i], author = m.author ? headOf(m.authorNumber, m.author) : undefined;
    if (m.human || !author || !shown.has(author)) continue;
    for (const reader of new Set(m.readers.map((c, rank) => headOf(m.readerNumbers?.[rank], c)))) {
      if (!reader || reader === author || !shown.has(reader)) continue;
      const id = JSON.stringify([m.thread, ...[author, reader].sort()]);
      const known = out.get(id);
      if (known) known.count += 1;
      else out.set(id, { thread: m.thread, from: author, to: reader, count: 1 });
    }
  }
  return [...out.values()].sort((a, b) => b.count - a.count);
}
