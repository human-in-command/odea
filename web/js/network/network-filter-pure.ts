import { armedWakeup, drawnThreadSessions } from './network-pure.ts';
import { lineKey, memberKeys } from '../sessions/session-relays-pure.ts';
import { isHibernatedSession } from '../sessions/warm-hibernate-pure.ts';

import type { UiOverviewThread as FilterThread } from '../../../tests/front/types/api.generated.js';
export type { FilterThread };

export interface FilterLink {
  from: string;
  to: string;
  session?: boolean;
}

export type FilterCounts = {
  all: number;
  working: number;
  job: number;
  scheduled: number;
  hibernated: number;
};

// Grace period before a session fades out after leaving a filter.
export const HOLD_MS = 5000;

export function pressFilter(chosen: Set<string>, key: string|null): Set<string> {
  const out = new Set(key === null ? [] : chosen);
  if (key !== null && !out.delete(key)) out.add(key);
  return out;
}

export function filterCounts(kinds: string[][]): FilterCounts {
  const out = ({
    all: kinds.length, working: 0, job: 0, scheduled: 0, hibernated: 0,
  } as Record<string, number>);
  for (const list of kinds) for (const k of list) out[k] += 1;
  return (out as unknown as FilterCounts);
}

export function scheduledThreads(threads: FilterThread[]|null|undefined): FilterThread[] {
  return (threads || []).filter((t) => t.state === 'open' && armedWakeup(t));
}

export function seatedCodes(threads: FilterThread[]): Set<string> {
  const out = new Set<string>();
  for (const t of threads) {
    for (const p of drawnThreadSessions(t)) out.add(lineKey(p));
    for (const key of memberKeys(t)) out.add(key);
  }
  return out;
}

export function keptForState(kinds: string[], chosen: Set<string>): boolean {
  return kinds.some((k) => k !== 'scheduled' && chosen.has(k));
}

export function heldSessions(memory: Map<string, number>, matching: Iterable<string>, nowMs: number, hovered: string|null = null): Set<string> {
  for (const id of matching) memory.set(id, nowMs);
  if (hovered !== null && memory.has(hovered)) memory.set(hovered, nowMs);
  for (const [id, at] of memory) if (nowMs - at >= HOLD_MS) memory.delete(id);
  return new Set(memory.keys());
}

// Seated sessions shown only for an armed wakeup bring just their armed threads.
export function keptNodes(sessions: Set<string>, links: FilterLink[], anchors: string[] = [], seated: Set<string> = new Set(), armed: Set<string> = new Set()): Set<string> {
  const threads = new Set<string>();
  for (const l of links) {
    if (l.session && (sessions.has(l.from) || (seated.has(l.from) && armed.has(l.to)))) threads.add(l.to);
  }
  const out = new Set([...sessions, ...seated, ...threads, ...anchors]);
  for (const l of links) if (!l.session && threads.has(l.to)) out.add(l.from);
  return out;
}

export function fadeStep(value: number, target: number, dt: number, fadeMs: number): number {
  const step = fadeMs > 0 ? dt / fadeMs : 1;
  return target > value ? Math.min(target, value + step) : Math.max(target, value - step);
}

export function inWedge(p: {x: number, z: number}, q: {aStart: number, aEnd: number, rIn: number, rOut: number}): boolean {
  const r = Math.hypot(p.x, p.z), turn = Math.PI * 2;
  const a = (((Math.atan2(p.z, p.x) - q.aStart) % turn) + turn) % turn;
  return r >= q.rIn && r <= q.rOut && a <= q.aEnd - q.aStart;
}

export function inDisc(p: {x: number, z: number}, s: {x: number, z: number, r: number}): boolean {
  return Math.hypot(p.x - s.x, p.z - s.z) <= s.r;
}

export function isMonitorUnreachable(session: { state?: string, hibernated?: boolean, handoff?: { state?: string } | null } | null | undefined, state: string): boolean {
  return !!session && session.state !== 'ended' && !isHibernatedSession(session) && state === 'injoignable';
}

const TOOLS_GAP = 30;

export function besideTools(toolsEnd: number, width: number, room: number): number | null {
  const free = toolsEnd + TOOLS_GAP;
  if ((room - width) / 2 >= free) return null;
  return Math.max(0, Math.min(free, room - width - TOOLS_GAP));
}
