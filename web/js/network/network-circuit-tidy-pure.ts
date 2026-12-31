import type { Laid, Board } from './network-circuit-routing-pure.ts';
import { waysOf } from './network-circuit-routing-pure.ts';
import { lentTeamOf } from './network-g5-perimeter-pure.ts';

export type At = { x: number; z: number };
export type Circle = { x: number; z: number; R: number };
export type GroundWay = { from: Circle; to: Circle };
export type GlideItem = { id: string; from: At; to: At };
export type GlideEnd = {
  sessions: Map<string, At>;
  islands: Array<{ repo: string; x: number; z: number; R: number; members?: string[] }>;
};
export type Phase = 'kept' | 'old' | 'new';
export type Part = { id: string; phase: Phase; from: Laid; to: Laid; hubFrom: At; hubTo: At };
export type Pending = { sig: string | null; since: number | null; last: number };
export type Clock = { done: number; speed: number; clear: number };

export function islandSessionsForTidy<T extends { isMine?: boolean; lentTeam?: unknown }>(sessions: T[], sharing: import('./network-g5-measures-pure.ts').Sharing|null|undefined): T[] {
  if (!sharing) return sessions;
  return sessions.filter((s) => {
    if (s.isMine === false) return false;
    const lentTeam = 'lentTeam' in s ? s.lentTeam : lentTeamOf(s, sharing, true);
    return lentTeam == null;
  });
}

export const TIMING = { QUIET: 5000, MOST: 30_000, GLIDE: 7000, STOP: 300, RESUME: 1000, SOFT: 600, FRAME: 100 };
const FADE = { from: 0.35, span: 0.3 }, SAME = 12, SAMPLES = 16, NEAR = 0.6;
const REAIM_TAIL = 2000, REAIM_SHIFT = 1, REAIM_EPS = 1e-6;


export const pending = (): Pending => ({ sig: null, since: null, last: 0 });

export function sharingOf(sessions: {id: string, repo: string}[], nets: {ends: string[]}[]) {
  const here = new Set(sessions.map((s) => s.id));
  const shared = nets.map((n) => [...new Set(n.ends)].filter((e) => here.has(e)).sort()).filter((e) => e.length > 1);
  return JSON.stringify([sessions.map((s) => `${s.id} ${s.repo}`).sort(), [...new Set(shared.map(String))].sort()]);
}

export function repoSharingMap(sessions: {id: string, repo: string}[], nets: {ends: string[]}[]): Map<string, string> {
  const byRepo: Map<string, {id: string, repo: string}[]> = new Map();
  for (const s of sessions) {
    let list = byRepo.get(s.repo);
    if (!list) byRepo.set(s.repo, list = []);
    list.push(s);
  }
  const out: Map<string, string> = new Map();
  for (const [repo, list] of byRepo) {
    const here = new Set(list.map((s) => s.id));
    const touched = nets.map((n) => [...new Set(n.ends)].sort()).filter((e) => e.length > 1 && e.some((id) => here.has(id)));
    out.set(repo, JSON.stringify([list.map((s) => s.id).sort(), [...new Set(touched.map(String))].sort()]));
  }
  return out;
}

export function noteSharing(p: Pending, sig: string, now: number): boolean {
  if (p.sig === sig) return false;
  const first = p.sig === null;
  p.sig = sig;
  if (first) return false;
  p.since ??= now;
  p.last = now;
  return true;
}

export function driftOf(grounds: Map<string, import('./network-circuit-places-pure.ts').Ground>) {
  const repos = [], told = [];
  for (const [repo, { aim, at, seats }] of grounds) {
    if (!aim) continue;
    const dx = aim.x - (at?.x ?? aim.x), dz = aim.z - (at?.z ?? aim.z);
    const off = [...aim.seats].some(([name, to]) => {
      const from = seats.get(name);
      return !!from && Math.hypot(to.x - from.x + dx, to.z - from.z + dz) > 1;
    });
    if (!off) continue;
    repos.push(repo);
    told.push([repo, Math.round(aim.x), Math.round(aim.z), [...aim.seats].map(([n, p]) => [n, Math.round(p.x), Math.round(p.z)])]);
  }
  return { repos, sig: told.length ? JSON.stringify(told) : '' };
}

export const lookingClose = (framed: number|undefined, distance: number) => !!framed && distance < framed * NEAR;

export const tidyDue = (p: Pending, now: number) => p.since !== null && (now - p.last >= TIMING.QUIET || now - p.since >= TIMING.MOST);

export const glideClock = (): Clock => ({ done: 0, speed: 0, clear: TIMING.RESUME });

export function stepClock(c: Clock, dt: number, looked: boolean): number {
  if (looked) {
    c.clear = 0;
    c.speed = Math.max(0, c.speed - Math.min(dt, TIMING.FRAME) / TIMING.STOP);
  } else {
    c.clear += Math.min(dt, TIMING.FRAME);
    if (c.clear >= TIMING.RESUME) c.speed = Math.min(1, c.speed + Math.min(dt, TIMING.FRAME) / TIMING.SOFT);
  }
  c.done = Math.min(TIMING.GLIDE, c.done + Math.min(dt, TIMING.FRAME) * c.speed);
  return eased(c);
}

export function eased(c: Clock) {
  const t = c.done / TIMING.GLIDE;
  return t * t * (3 - 2 * t);
}

const mix = (a: number, b: number, k: number) => (k >= 1 ? b : a + (b - a) * k);
const reanchor = (cur: number, to: number, k: number) => (1 - k > REAIM_EPS ? cur - (to - cur) * (k / (1 - k)) : to);

export const itemAt = (item: GlideItem, k: number): At => ({
  x: mix(item.from.x, item.to.x, k),
  z: mix(item.from.z, item.to.z, k),
});

export const groundAt = (way: GroundWay, k: number): Circle => ({
  x: mix(way.from.x, way.to.x, k),
  z: mix(way.from.z, way.to.z, k),
  R: mix(way.from.R, way.to.R, k),
});

function arrivalSpot(
  id: string,
  to: At,
  memberRepo: Map<string, string>,
  curGrounds: Map<string, Circle>,
  toGrounds: Map<string, Circle>,
  repoOf?: (id: string) => string | undefined,
): At {
  const repo = memberRepo.get(id) ?? repoOf?.(id);
  const curCircle = repo ? curGrounds.get(repo) : undefined;
  const toCircle = repo ? toGrounds.get(repo) : undefined;
  if (!curCircle || !toCircle || toCircle.R <= 0) return to;
  const scale = Math.min(1, curCircle.R / toCircle.R);
  return { x: curCircle.x + (to.x - toCircle.x) * scale, z: curCircle.z + (to.z - toCircle.z) * scale };
}

// Adjust start anchors to refreshed arrival targets so the displayed scene stays continuous at k.
export function reaimGlide(
  items: GlideItem[],
  grounds: Map<string, GroundWay>,
  clock: Clock,
  k: number,
  end: GlideEnd,
  repoOf?: (id: string) => string | undefined,
): { items: GlideItem[]; grounds: Map<string, GroundWay>; k: number } {
  const itemById = new Map(items.map((item) => [item.id, item]));
  const toGrounds = new Map(end.islands.map((i) => [i.repo, { x: i.x, z: i.z, R: i.R }]));
  const curGrounds = new Map<string, Circle>();
  const memberRepo = new Map<string, string>();
  for (const island of end.islands) for (const id of island.members || []) memberRepo.set(id, island.repo);
  let shifted = false;
  for (const [repo, to] of toGrounds) {
    const prev = grounds.get(repo);
    if (prev) {
      curGrounds.set(repo, groundAt(prev, k));
      if (Math.hypot(to.x - prev.to.x, to.z - prev.to.z) > REAIM_SHIFT || Math.abs(to.R - prev.to.R) > REAIM_SHIFT) shifted = true;
    } else {
      curGrounds.set(repo, to);
    }
  }
  const curItems = new Map<string, At>();
  for (const [id, to] of end.sessions) {
    const prev = itemById.get(id);
    if (prev) {
      curItems.set(id, itemAt(prev, k));
      if (Math.hypot(to.x - prev.to.x, to.z - prev.to.z) > REAIM_SHIFT) shifted = true;
    } else {
      const cur = arrivalSpot(id, to, memberRepo, curGrounds, toGrounds, repoOf);
      curItems.set(id, cur);
      if (Math.hypot(to.x - cur.x, to.z - cur.z) > REAIM_SHIFT) shifted = true;
    }
  }
  let nextK = k;
  const floor = TIMING.GLIDE - REAIM_TAIL;
  if (shifted && clock.done > floor) {
    clock.done = floor;
    nextK = eased(clock);
  }
  const nextGrounds = new Map<string, GroundWay>();
  for (const [repo, to] of toGrounds) {
    const prev = grounds.get(repo);
    if (prev && nextK === k && prev.to.x === to.x && prev.to.z === to.z && prev.to.R === to.R) {
      nextGrounds.set(repo, prev);
      continue;
    }
    const cur = curGrounds.get(repo) ?? to;
    nextGrounds.set(repo, {
      from: { x: reanchor(cur.x, to.x, nextK), z: reanchor(cur.z, to.z, nextK), R: reanchor(cur.R, to.R, nextK) },
      to,
    });
  }
  const nextItems: GlideItem[] = [];
  for (const [id, to] of end.sessions) {
    const prev = itemById.get(id);
    if (prev && nextK === k && prev.to.x === to.x && prev.to.z === to.z) {
      nextItems.push(prev);
      continue;
    }
    const cur = curItems.get(id) ?? to;
    nextItems.push({
      id,
      from: { x: reanchor(cur.x, to.x, nextK), z: reanchor(cur.z, to.z, nextK) },
      to,
    });
  }
  return { items: nextItems, grounds: nextGrounds, k: nextK };
}

const span = (a: At, b: At) => Math.hypot(b.x - a.x, b.z - a.z);

function alongOf(way: At[]) {
  const at = [0];
  for (let i = 1; i < way.length; i++) at.push(at[i - 1] + span(way[i - 1], way[i]));
  return at;
}

export function bent(way: At[], from: At, to: At, whole?: number) {
  const along = alongOf(way), total = whole || along[along.length - 1] || 1;
  return way.map((p, i) => {
    const t = Math.min(1, along[i] / total);
    return { x: p.x + from.x + (to.x - from.x) * t, z: p.z + from.z + (to.z - from.z) * t };
  });
}

function sampled(way: At[]) {
  const along = alongOf(way), total = along[along.length - 1];
  let i = 1;
  return Array.from({ length: SAMPLES + 1 }, (_, k) => {
    const d = total * k / SAMPLES;
    while (i < way.length - 1 && along[i] < d) i++;
    const a = way[i - 1], b = way[i] || a, long = along[i] - along[i - 1], t = long ? (d - along[i - 1]) / long : 0;
    return { x: a.x + (b.x - a.x) * t, z: a.z + (b.z - a.z) * t };
  });
}

const scaled = (d: At, k: number) => ({ x: d.x * k, z: d.z * k });

function bentLaid(laid: Laid, move: (end: string) => At, k: number, pad: At) {
  const ends = laid.sig.split(' ').map((s) => s.slice(0, s.lastIndexOf('@')));
  const tracks = laid.tracks.map((t) => {
    const from = scaled(move(t.end), k), to = scaled(laid.pad ? pad : move(ends.find((e) => e !== t.end) || ''), k);
    const whole = alongOf(t.points).at(-1);
    return { ...t, points: bent(t.points, from, to), ...(t.drawn && { drawn: bent(t.drawn, from, to, whole) }) };
  });
  return { ...laid, tracks, pad: laid.pad && { x: laid.pad.x + pad.x * k, z: laid.pad.z + pad.z * k } };
}

function sameWay(was: Laid, now: Laid, move: (end: string) => At) {
  if (!was.pad !== !now.pad || was.tracks.length !== now.tracks.length) return false;
  const pad = padMove(was, now), moved = bentLaid(was, move, 1, pad);
  return now.tracks.every((t) => {
    const old = moved.tracks.find((o) => o.end === t.end);
    if (!old || !old.drawn !== !t.drawn) return false;
    const a = sampled(old.points), b = sampled(t.points);
    return a.every((p, i) => span(p, b[i]) <= SAME);
  });
}

const padMove = (was: Laid, now: Laid) => was.pad && now.pad
  ? { x: now.pad.x - was.pad.x, z: now.pad.z - was.pad.z } : { x: 0, z: 0 };

const endsOf = (laid: Laid) => laid.sig.split(' ').map((s) => s.slice(0, s.lastIndexOf('@')));
const hubOf = (laid: Laid) => waysOf(laid, endsOf(laid)).hub;

export const fadeAt = (k: number): number => Math.max(0, Math.min(1, (k - FADE.from) / FADE.span));

export function glidePlan(was: Board, now: Board, move: (end: string) => At): Part[] {
  return [...now].flatMap(([id, next]) => {
    const old = was.get(id), pad = old ? padMove(old, next) : { x: 0, z: 0 };
    const from = bentLaid(next, move, -1, pad), to = next;
    if (old && sameWay(old, next, move)) return [part(id, 'kept', { ...from, spot: old.spot }, to, hubOf(old), hubOf(to))];
    const came = part(id, 'new', from, to, hubOf(from), hubOf(to));
    if (!old) return [came];
    const gone = bentLaid(old, move, 1, pad);
    return [part(id, 'old', old, gone, hubOf(old), hubOf(gone)), came];
  });
}

const part = (id: string, phase: Phase, from: Laid, to: Laid,
  hubFrom: At, hubTo: At): Part => ({ id, phase, from, to, hubFrom, hubTo });

const between = (a: At, b: At, k: number) => ({ x: a.x + (b.x - a.x) * k, z: a.z + (b.z - a.z) * k });

function laidAt({ from, to }: Part, k: number): Laid {
  const tracks = from.tracks.map((t, i) => ({ ...t, points: t.points.map((q, j) => between(q, to.tracks[i].points[j], k)),
    ...(t.drawn && { drawn: t.drawn.map((q, j) => between(q, (to.tracks[i].drawn as At[])[j], k)) }) }));
  const spot = from.spot === undefined || to.spot === undefined ? to.spot : from.spot + (to.spot - from.spot) * k;
  return { ...to, tracks, spot, pad: from.pad && to.pad && between(from.pad, to.pad, k) };
}

export function glideAt(plan: Part[], k: number) {
  const late = fadeAt(k) >= 0.5;
  const board: Board = new Map();
  const hubs: Map<string, At> = new Map();
  const ways: Map<string, At[]> = new Map();
  const changed = new Set(plan.filter((p) => p.phase === 'old').map((p) => p.id));
  for (const p of plan) {
    if (changed.has(p.id) && p.phase === (late ? 'old' : 'new')) continue;
    const laid = laidAt(p, k);
    board.set(p.id, laid);
    hubs.set(p.id, between(p.hubFrom, p.hubTo, k));
    for (const [end, way] of waysOf(laid, endsOf(laid)).ways) ways.set(`${p.id}|${end}`, way);
  }
  return { board, hubs, ways };
}
