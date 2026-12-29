import { G5 } from './network-g5-measures-pure.ts';
import { drawn, placeOrder, sessionSpacing } from './network-places-pure.ts';

// Width multipliers by rank: individual, team lead, lead of leads.
export const CITY_WIDTHS = [1.4, 2, 2.5];
const WIDENS = true;
const WIDEST = 2.5;

export function cityWidth(threads: number) {
  return CITY_WIDTHS[0] * (WIDENS ? Math.min(WIDEST, 1 + 0.2 * Math.log2(1 + threads)) : 1);
}

export function writtenCounts(
  threads: { state?: string; sessions?: { code: string; messages: number }[] | null }[],
  idOf: (code: string) => string | null,
): Map<string, number> {
  const counts: Map<string, number> = new Map();
  for (const t of threads) {
    if (t.state === 'closed') continue;
    const who = new Set((t.sessions || []).filter((p) => p.messages > 0).map((p) => idOf(p.code)));
    for (const id of who) if (id) counts.set(id, (counts.get(id) || 0) + 1);
  }
  return counts;
}
export const CITY_HEIGHT = 200;
export const CITY_WORK_CAP = 45 * 60;
const HALF_HOUR = 30 * 60;
const AIR = 3, FULL = 0.5;
const LONE = { from: 7, step: 1.3 }, SHARED = { from: 38, step: 2 }, GROWTH = 1.2;
const LONE_MOST = 3;
// Golden angle turn between spiral seats.
const GOLDEN = Math.PI * (3 - Math.sqrt(5));
const SPIRAL = 1.8, APART = 1.8, DETOUR = 5;
const TURNS = 8;
const OUT = 0.45, FURTHER = 0.47, WITHIN = 0.95;
const GROVE_LEAST = 3;

export interface Citizen {
  id: string;
  code?: string | null;
  handoffCodes?: string[] | null;
  launcher?: string | null;
  started?: number | null;
  chain?: string | null;
  lx?: number;
  lz?: number;
  rank?: number;
  head?: boolean;
}
export interface Cell { x: number; z: number; team: string | null | undefined; taken: boolean }
export interface Seat { x: number; z: number; team: string; tree: string }
export interface Ground {
  size: number;
  seats: Map<string, Seat>;
  at?: { x: number; z: number };
  aim?: { x: number; z: number; R: number; seats: Map<string, { x: number; z: number }> };
}

// Current + previous half-hour plus unelapsed fraction of the third prevents drops at boundaries.
export function cityWorkShare(halfHours: number[] | null | undefined, nowMs: number) {
  const h = halfHours || [], back = (k: number) => h[h.length - k] || 0;
  const left = 1 - (nowMs / 1000 % HALF_HOUR) / HALF_HOUR;
  const seconds = back(1) + back(2) + back(3) * left;
  return Math.max(0, Math.min(100, seconds / CITY_WORK_CAP * 100));
}

export const CITY_CONTEXT_CAP = 300_000;
export const CITY_CUMULATIVE_SHARE = 10;
const ASLEEP = 4, NOTE_ADDS = 14, LONG_NOTE = 16_000;

export function cityContextShare(tokens: number | null | undefined, nature?: string | null) {
  if (nature === 'cumulative') {
    return tokens != null && Number.isFinite(tokens) && tokens > 0 ? CITY_CUMULATIVE_SHARE : 0;
  }
  return Math.max(0, Math.min(100, (tokens || 0) / CITY_CONTEXT_CAP * 100));
}

export function citySleepShare(noteChars: number | null | undefined) {
  return ASLEEP + NOTE_ADDS * Math.min(1, (noteChars || 0) / LONG_NOTE);
}

export function contextTokensAt(halfHours: (number | null)[] | null | undefined, nowMs: number, atMs: number) {
  if (!halfHours) return null;
  const half = HALF_HOUR * 1000;
  const back = Math.max(0, Math.floor(nowMs / half) - Math.floor((atMs - 1) / half));
  for (let i = halfHours.length - 1 - back; i >= 0; i--) {
    const tokens = halfHours[i];
    if (tokens != null) return tokens;
  }
  return null;
}

export function cityContextAt(halfHours: (number | null)[] | null | undefined, nowMs: number, atMs: number, nature?: string | null) {
  const tokens = contextTokensAt(halfHours, nowMs, atMs);
  return tokens === null ? null : cityContextShare(tokens, nature);
}

const CITY_WORKED_S = 300;

export function cityWorkAt(halfHours: number[] | null | undefined, nowMs: number, atMs: number) {
  const h = halfHours || [], half = HALF_HOUR * 1000;
  const back = Math.max(0, Math.floor(nowMs / half) - Math.floor((atMs - 1) / half));
  const until = h.slice(0, Math.max(0, h.length - back));
  return { pct: cityWorkShare(until, back ? atMs - 1 : nowMs), works: (until[until.length - 1] || 0) >= CITY_WORKED_S };
}

// Unborn when started after replay instant and chain had no work yet.
export function markThen(
  sessions: Array<{
    work_half_hours?: number[] | null;
    context_half_hours?: (number | null)[] | null;
    metrics?: { nature?: string | null } | null;
    started_at?: string;
    __then?: unknown;
  }>,
  atMs: number | null,
  nowMs: number,
) {
  for (const s of sessions) {
    if (atMs === null) { delete s.__then; continue; }
    const then = cityWorkAt(s.work_half_hours, nowMs, atMs);
    s.__then = { ...then, context: cityContextAt(s.context_half_hours, nowMs, atMs, s.metrics?.nature), tokens: contextTokensAt(s.context_half_hours, nowMs, atMs), unborn: Date.parse(s.started_at!) >= atMs && !then.pct && !then.works };
  }
}

// Sorted nearest-first so a larger ground is a superset of a smaller one.
function ground(size: number, spacing: number) {
  const m = Math.ceil(Math.sqrt(size)) + 3;
  const cells: Cell[] = [];
  for (let i = -m; i <= m; i++) for (let j = -m; j <= m; j++) {
    cells.push({ x: spacing * (i + (j & 1) / 2), z: spacing * Math.sqrt(3) / 2 * j, team: undefined, taken: false });
  }
  cells.sort((a, b) => Math.hypot(a.x, a.z) - Math.hypot(b.x, b.z) || a.x - b.x || a.z - b.z);
  cells.length = size;
  return cells;
}

// Reclaim seats of departed sessions oldest-first while keeping present sessions pinned.
function takeBack(seats: Map<string, Seat>, present: Set<string>, room: number) {
  for (const name of [...seats.keys()]) {
    if (seats.size <= room) return;
    if (!present.has(name)) seats.delete(name);
  }
}

function sizeOf(count: number, had: number | undefined) {
  if (had) {
    let size = had;
    while (count > size * FULL) size = Math.ceil(size * GROWTH);
    return size;
  }
  const { from, step } = count > LONE_MOST ? SHARED : LONE;
  let size = from;
  while (size < count * AIR) size = Math.ceil(size * step);
  return size;
}

const nameOf = (n: Citizen) => n.chain || n.id;

// Oldest chain first, launcher before launched; ignores missing or cyclic launchers.
export function families(ordered: Citizen[]) {
  const byCode: Map<string, Citizen> = new Map();
  for (const n of ordered) {
    for (const code of [n.code, ...(n.handoffCodes || [])]) if (code) byCode.set(code, n);
  }
  const parent: Map<Citizen, Citizen> = new Map();
  for (const n of ordered) {
    const lead = n.launcher ? byCode.get(n.launcher) : undefined;
    let up = lead;
    while (up && up !== n) up = parent.get(up);
    if (lead && !up) parent.set(n, lead);
  }
  const turns: Set<Citizen> = new Set();
  const turn = (n: Citizen) => {
    if (turns.has(n)) return;
    const lead = parent.get(n);
    if (lead) turn(lead);
    turns.add(n);
  };
  ordered.forEach(turn);
  return { turns: [...turns], parent };
}

export function setRanks(m: Citizen[], parent: Map<Citizen, Citizen>) {
  for (const n of m) n.rank = 0;
  for (const lead of parent.values()) lead.rank = 1;
  for (const lead of parent.values()) {
    const above = parent.get(lead);
    if (above) above.rank = 2;
  }
}

function take(cells: Cell[], seat: Seat, spacing: number) {
  for (const c of cells) {
    const d = Math.hypot(c.x - seat.x, c.z - seat.z);
    if (d < spacing / 2) c.taken = true;
    if (d < spacing * APART) c.team = c.team === undefined || c.team === seat.tree ? seat.tree : null;
  }
}

function cellFor(cells: Cell[], wish: { x: number; z: number }, team: string, spacing: number) {
  let clear = null, near = null, clearAt = Infinity, nearAt = Infinity;
  for (const c of cells) {
    if (c.taken) continue;
    const d = Math.hypot(c.x - wish.x, c.z - wish.z);
    if (d < nearAt - 1e-9) { near = c; nearAt = d; }
    if (d < clearAt - 1e-9 && (c.team === undefined || c.team === team)) { clear = c; clearAt = d; }
  }
  // Ground is at most half full so a cell is always free.
  return (clear && clearAt < nearAt + spacing * DETOUR ? clear : near) as Cell;
}

function wishOf(
  name: string,
  team: { x: number; z: number; count: number } | undefined,
  first: boolean,
  R: number,
  spacing: number,
) {
  const polar = (rho: number, a: number) => ({ x: Math.cos(a) * rho, z: Math.sin(a) * rho });
  const turn = drawn(name) * Math.PI * 2;
  if (!team) return polar(first ? 0 : R * (OUT + FURTHER * Math.sqrt(drawn(name + '/far'))), turn);
  const rho = spacing * SPIRAL * Math.sqrt(team.count), a = team.count * GOLDEN + turn;
  for (let k = 0; k < TURNS; k++) {
    const spot = polar(rho, a + k * GOLDEN), x = team.x + spot.x, z = team.z + spot.z;
    if (Math.hypot(x, z) <= R * WITHIN) return { x, z };
  }
  // Fallback inside ground rather than piling on the edge when spiral overflows.
  return polar(R * WITHIN * Math.sqrt(drawn(name + '/in')), turn);
}

function grovesOf(m: Citizen[], seats: Map<string, Seat>, R: number, spacing: number) {
  const teams: Map<string, { id: string; x: number; z: number }[]> = new Map();
  const leads = new Set(m.filter((n) => n.rank).map(nameOf));
  for (const n of m) {
    const seat = seats.get(nameOf(n)) as Seat;
    const team = leads.has(nameOf(n)) ? nameOf(n) : seat.team;
    if (!teams.has(team)) teams.set(team, []);
    teams.get(team)?.push({ id: n.id, x: seat.x, z: seat.z });
  }
  return [...teams.values()].filter((g) => g.length >= GROVE_LEAST).map((g) => {
    const x = g.reduce((a, n) => a + n.x, 0) / g.length, z = g.reduce((a, n) => a + n.z, 0) / g.length;
    const far = Math.sqrt(g.reduce((a, n) => a + (n.x - x) ** 2 + (n.z - z) ** 2, 0) / g.length);
    const r = Math.max(spacing, Math.min(far * 1.15 + spacing * 0.6, (R - Math.hypot(x, z)) / 1.1));
    return { x, z, r, ids: g.map((n) => n.id) };
  });
}

function teamOf(seats: Map<string, Seat>, lead: string) {
  const at = seats.get(lead);
  if (!at) return undefined;
  let count = 1;
  for (const s of seats.values()) if (s.team === lead && s !== at) count++;
  return { x: at.x, z: at.z, count };
}

export function seatCity<T extends Citizen>(members: T[], r = G5, kept?: Ground) {
  const m = placeOrder(members), spacing = sessionSpacing(r);
  const { turns, parent } = families(m);
  setRanks(m, parent);
  const seats: Map<string, Seat> = new Map(kept?.seats);
  const newcomers = turns.filter((n) => !seats.has(nameOf(n)));
  if (kept) takeBack(seats, new Set(m.map(nameOf)), Math.floor(kept.size * FULL) - newcomers.length);
  const size = sizeOf(seats.size + newcomers.length, kept?.size);
  const cells = ground(size, spacing);
  const last = cells[cells.length - 1];
  const R = Math.hypot(last.x, last.z) + spacing / 2;
  for (const seat of seats.values()) take(cells, seat, spacing);
  for (const n of newcomers) {
    const lead = parent.get(n);
    const above = lead && seats.get(nameOf(lead)) as Seat;
    const team = lead ? nameOf(lead) : nameOf(n), tree = above ? above.tree : nameOf(n);
    const cell = cellFor(cells, wishOf(nameOf(n), lead && teamOf(seats, team), !seats.size, R, spacing), tree, spacing);
    const seat = { x: cell.x, z: cell.z, team, tree };
    seats.set(nameOf(n), seat);
    take(cells, seat, spacing);
  }
  for (const n of m) {
    const seat = seats.get(nameOf(n)) as Seat;
    n.lx = seat.x; n.lz = seat.z;
  }
  return { m, R, groves: grovesOf(m, seats, R, spacing), kept: { size, seats } as Ground };
}
