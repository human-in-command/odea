
// Width multipliers by rank: individual, team lead, lead of leads.
export const PLACE_WIDTHS = [1.4, 2, 2.5];
const WIDENS = true;
const WIDEST = 2.5;

export function placeWidth(threads: number) {
  return PLACE_WIDTHS[0] * (WIDENS ? Math.min(WIDEST, 1 + 0.2 * Math.log2(1 + threads)) : 1);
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
export const CIRCUIT_HEIGHT = 200;
export const CIRCUIT_WORK_CAP = 45 * 60;
const HALF_HOUR = 30 * 60;
// Golden angle turn between spiral seats.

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
export interface Seat { x: number; z: number; team: string; tree: string }
export interface Ground {
  size: number;
  seats: Map<string, Seat>;
  at?: { x: number; z: number };
  aim?: { x: number; z: number; R: number; seats: Map<string, { x: number; z: number }> };
}

// Current + previous half-hour plus unelapsed fraction of the third prevents drops at boundaries.
export function circuitWorkShare(halfHours: number[] | null | undefined, nowMs: number) {
  const h = halfHours || [], back = (k: number) => h[h.length - k] || 0;
  const left = 1 - (nowMs / 1000 % HALF_HOUR) / HALF_HOUR;
  const seconds = back(1) + back(2) + back(3) * left;
  return Math.max(0, Math.min(100, seconds / CIRCUIT_WORK_CAP * 100));
}

export const CIRCUIT_CONTEXT_CAP = 300_000;
export const CIRCUIT_CUMULATIVE_SHARE = 10;

export function circuitContextShare(tokens: number | null | undefined, nature?: string | null) {
  if (nature === 'cumulative') {
    return tokens != null && Number.isFinite(tokens) && tokens > 0 ? CIRCUIT_CUMULATIVE_SHARE : 0;
  }
  return Math.max(0, Math.min(100, (tokens || 0) / CIRCUIT_CONTEXT_CAP * 100));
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

export function circuitContextAt(halfHours: (number | null)[] | null | undefined, nowMs: number, atMs: number, nature?: string | null) {
  const tokens = contextTokensAt(halfHours, nowMs, atMs);
  return tokens === null ? null : circuitContextShare(tokens, nature);
}

const CIRCUIT_WORKED_S = 300;

export function circuitWorkAt(halfHours: number[] | null | undefined, nowMs: number, atMs: number) {
  const h = halfHours || [], half = HALF_HOUR * 1000;
  const back = Math.max(0, Math.floor(nowMs / half) - Math.floor((atMs - 1) / half));
  const until = h.slice(0, Math.max(0, h.length - back));
  return { pct: circuitWorkShare(until, back ? atMs - 1 : nowMs), works: (until[until.length - 1] || 0) >= CIRCUIT_WORKED_S };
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
    const then = circuitWorkAt(s.work_half_hours, nowMs, atMs);
    s.__then = { ...then, context: circuitContextAt(s.context_half_hours, nowMs, atMs, s.metrics?.nature), tokens: contextTokensAt(s.context_half_hours, nowMs, atMs), unborn: Date.parse(s.started_at!) >= atMs && !then.pct && !then.works };
  }
}

// Sorted nearest-first so a larger ground is a superset of a smaller one.

// Reclaim seats of departed sessions oldest-first while keeping present sessions pinned.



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





