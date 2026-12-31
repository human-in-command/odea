export const ELECTRONS = {
  tripMs: 3200, // >=3s visible transit; next electron on same line/direction waits for arrival
  maxWaitMs: 15000, // drop rather than bunch beyond this queue wait
  trainee: 4,
  pasTrainee: 0.035,
  memory: 400, // per-thread message cap for delivery counting
  battementMs: 1800,
  relectureMs: 4000,
  attenteTraitMs: 25000,
};

// Sizes in px (radii) and opacities [0..1]; coeurBlanc mixes --text into core.
export const LIGHT = {
  coeurPx: 4,
  coreMinUnit: 1.75,
  coeurBlanc: 0.7,
  coeurOpacite: 1,
  traineeCoeur: 0.9,
  traineeFondu: 0.6,
  traineeRetrait: 0.13,
  haloPx: 20,
  haloMinUnit: 3.3,
  haloOpacite: 0.95,
  haloTrainee: 0.7,
  haloRetrait: 0.17,
  haloCoeur: 0.55,
};

export function electronLook(k: number, trail: number): { coeurPx: number, opaciteCoeur: number, haloPx: number, opaciteHalo: number } {
  const L = LIGHT;
  if (!k) return { coeurPx: L.coeurPx, opaciteCoeur: L.coeurOpacite, haloPx: L.haloPx, opaciteHalo: L.haloOpacite };
  const f = k / (trail + 1);
  return {
    coeurPx: L.coeurPx * (1 - L.traineeRetrait * k),
    opaciteCoeur: L.traineeCoeur * (1 - L.traineeFondu * f),
    haloPx: L.haloPx * (1 - L.haloRetrait * k),
    opaciteHalo: L.haloTrainee * (1 - f),
  };
}


export type TrackedMessage = { id: number; who: string | null };
export type Awaited = { id: number; thread_id: number; who: string | null; from: number; owed: Set<string> | null };
export type DeliveriesState = { base: number | string; credit: Map<string, number>; msgs: Map<number, TrackedMessage[]>; owing: Awaited[] };
export type PendingElectronEvent = { threadId: number; sens: 'envoi' | 'livraison'; invite: boolean; mid?: number; code?: string; session_id?: number; hum?: string | null };
export type ElectronEvent = { lien: string; sens: 'envoi' | 'livraison'; threadId?: number; mid?: number; invite?: boolean; code?: string; session_id?: number; hum?: string | null; couleur?: string };
export type QueuedElectron = ElectronEvent & { start: number };
export type ElectronQueue = { electrons: QueuedElectron[]; lastByKey: Map<string, number> };
export type IgnitionMap = Map<string, { retainedUntil: number }>;

export function createDeliveries(base: number | string): DeliveriesState {
  return { base, credit: new Map(), msgs: new Map(), owing: [] };
}

export function recordMessages(state: DeliveriesState, messageList: readonly { id: number, thread_id: number, who: string | null }[]) {
  for (const m of messageList) {
    let l = state.msgs.get(m.thread_id);
    if (!l) { l = []; state.msgs.set(m.thread_id, l); }
    l.push({ id: m.id, who: m.who });
    if (l.length > ELECTRONS.memory) l.splice(0, l.length - ELECTRONS.memory);
  }
}

export function recordDeliveries(state: DeliveriesState, deliveries: readonly { who: string, thread_id: number, upto: number }[]): Array<{ who: string, thread_id: number, n: number }> {
    const out: Array<{ who: string, thread_id: number, n: number }> = [];
  for (const x of deliveries) {
    const key = `${x.who}|${x.thread_id}`;
    const credit = state.credit.get(key);
    const before = credit !== undefined ? credit : Number(state.base);
    if (!(x.upto > before)) continue;
    state.credit.set(key, x.upto);
    const n = (state.msgs.get(x.thread_id) || [])
      .filter((m) => m.id > before && m.id <= x.upto && m.who !== x.who).length;
    if (n > 0) out.push({ who: x.who, thread_id: x.thread_id, n });
  }
  return out;
}

export function awaitDeliveries(state: DeliveriesState, messageList: readonly { id: number, thread_id: number, who: string | null }[], lands: number) {
  const baseNum = Number(state.base);
  for (const m of messageList) {
    if (m.id > baseNum) state.owing.push({ id: m.id, thread_id: m.thread_id, who: m.who, from: lands, owed: null });
  }
  if (state.owing.length > ELECTRONS.memory) state.owing.splice(0, state.owing.length - ELECTRONS.memory);
}

export function landDeliveries(state: DeliveriesState, electrons: readonly QueuedElectron[]) {
  for (const x of electrons) {
    if (x.sens !== 'envoi' || x.mid == null) continue;
    for (const d of state.owing) if (d.id === x.mid) d.from = x.start + ELECTRONS.tripMs;
  }
}

export function waitingThreads(state: DeliveriesState, takers: Map<number, { who: string, alias: string[] }[]>, now: number): Set<number> {
  const out: Set<number> = new Set();
  state.owing = state.owing.filter((d) => {
    const there = takers.get(d.thread_id);
    if (!there) return true;
    const received = (t: { who: string, alias: string[] }) => [t.who, ...t.alias]
      .some((key) => (state.credit.get(`${key}|${d.thread_id}`) ?? -Infinity) >= d.id);
    d.owed = new Set(there.filter((t) => t.who !== d.who && (!d.owed || d.owed.has(t.who)) && !received(t))
      .map((t) => t.who));
    if (d.owed.size && now >= d.from) out.add(d.thread_id);
    return d.owed.size > 0;
  });
  return out;
}

export function waitingPulse(now: number, reduced: boolean = false): number {
  if (reduced) return 1;
  return 0.5 - 0.5 * Math.cos((now % ELECTRONS.battementMs) / ELECTRONS.battementMs * 2 * Math.PI);
}

// Humans have no thread receipts; arrival counts as delivery for linked threads (excluding own messages).
export function humanParticipations(links: Iterable<{ __hum?: string | null, __tid?: number | null } | null | undefined>): Map<string, Set<number>> {
    const out: Map<string, Set<number>> = new Map();
  for (const l of links) {
    if (!l || !l.__hum || l.__tid == null) continue;
    let set = out.get(l.__hum);
    if (!set) { set = new Set(); out.set(l.__hum, set); }
    set.add(l.__tid);
  }
  return out;
}

export function humanDeliveries(messageList: readonly { thread_id: number, author?: string | null }[], participationList: Map<string, Set<number>>): Array<{ hum: string, thread_id: number, n: number }> {
    const account: Map<string, { hum: string, thread_id: number, n: number }> = new Map();
  for (const m of messageList) {
    for (const [hum, threads] of participationList) {
      if (!threads.has(m.thread_id) || m.author === hum) continue;
      const key = `${hum}|${m.thread_id}`;
      const x = account.get(key);
      if (x) x.n += 1; else account.set(key, { hum, thread_id: m.thread_id, n: 1 });
    }
  }
  return [...account.values()];
}

export function createQueue(): ElectronQueue {
  return { electrons: [], lastByKey: new Map() };
}

// Deliveries for a thread with a send in the same batch depart only after the first send arrives.
export function schedule(queue: ElectronQueue, eventList: readonly ElectronEvent[], now: number): ElectronQueue {
    const arrival: Map<number, number> = new Map();
    const place = (e: ElectronEvent, floorValue: number) => {
    const key = `${e.lien}|${e.sens}`;
    const prev = queue.lastByKey.get(key);
    const previousEntry = prev !== undefined ? prev + ELECTRONS.tripMs : floorValue;
    const start = Math.max(floorValue, previousEntry);
    if (start > floorValue + ELECTRONS.maxWaitMs) return null;
    queue.lastByKey.set(key, start);
    const x = { ...e, start };
    queue.electrons.push(x);
    return x;
  };
  // Sends first, then deliveries (distinct keys include direction).
    const deliveries: ElectronEvent[] = [];
  for (const e of eventList) {
    if (e.sens === 'livraison') { deliveries.push(e); continue; }
    const x = place(e, now);
    if (x && e.threadId != null) {
      const a = x.start + ELECTRONS.tripMs;
      const prevArrival = arrival.get(e.threadId);
      if (prevArrival === undefined || a < prevArrival) arrival.set(e.threadId, a);
    }
  }
  for (const e of deliveries) {
    const arr = e.threadId != null ? arrival.get(e.threadId) : undefined;
    place(e, arr !== undefined ? arr : now);
  }
  return queue;
}

const soften = (x: number) => (x < 0.5 ? 2 * x * x : 1 - 2 * (1 - x) * (1 - x));

export function advance(queue: ElectronQueue, now: number, { reduced = false }: { reduced?: boolean } = {}): Array<QueuedElectron & { p: number, trainee: number[] }> {
  queue.electrons = queue.electrons.filter((x) => now < x.start + ELECTRONS.tripMs);
    const out: Array<QueuedElectron & { p: number, trainee: number[] }> = [];
  for (const x of queue.electrons) {
    if (now < x.start) continue;
    const t = (now - x.start) / ELECTRONS.tripMs;
    const pos = (u: number) => { const q = soften(Math.max(0, Math.min(1, u))); return x.sens === 'livraison' ? 1 - q : q; };
    out.push({ ...x, p: reduced ? 0.5 : pos(t),
      trainee: reduced ? [] : Array.from({ length: ELECTRONS.trainee },
        (_, k) => pos(t - (k + 1) * ELECTRONS.pasTrainee)) });
  }
  return out;
}

// Strict ground truth: only light when workingServer is true; delay until delivery electron arrives.
export const IMPACT_LEAD_MS = 220;

export function createIgnition(): IgnitionMap { return new Map(); }

export function recordDeliveryImpact(ignition: IgnitionMap, nodeId: string | null | undefined, departureMs: number, durationMs: number = ELECTRONS.tripMs,
  { alreadyWorking = false }: { alreadyWorking?: boolean } = {}) {
  if (!nodeId || alreadyWorking) return;
  const retained = departureMs + durationMs - IMPACT_LEAD_MS;
  const previous = ignition.get(nodeId);
  ignition.set(nodeId, { retainedUntil: previous ? Math.min(previous.retainedUntil, retained) : retained });
}

export function workingSynced(ignition: IgnitionMap, nodeId: string | null | undefined, workingServer: boolean, nowMs: number): boolean {
  if (!nodeId) return workingServer;
  const e = ignition.get(nodeId);
  if (!workingServer) {
    if (e && nowMs >= e.retainedUntil) ignition.delete(nodeId);
    return false;
  }
  if (!e) return true;
  if (nowMs < e.retainedUntil) return false;
  ignition.delete(nodeId);
  return true;
}
