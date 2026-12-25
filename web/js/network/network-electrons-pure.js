// @ts-check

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

/**
 * @param {number} k
 * @param {number} trail
 * @returns {{ coeurPx: number, opaciteCoeur: number, haloPx: number, opaciteHalo: number }}
 */
export function electronLook(k, trail) {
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

/** @typedef {{ id: number, who: string | null }} TrackedMessage */
/** @typedef {{ id: number, thread_id: number, who: string | null, from: number, owed: Set<string> | null }} Awaited */
/** @typedef {{ base: number | string, credit: Map<string, number>, msgs: Map<number, TrackedMessage[]>, owing: Awaited[] }} DeliveriesState */
/** @typedef {{ threadId: number, sens: 'envoi' | 'livraison', invite: boolean, mid?: number, code?: string, hum?: string | null }} PendingElectronEvent */
/** @typedef {{ lien: string, sens: 'envoi' | 'livraison', threadId?: number, mid?: number, invite?: boolean, code?: string, hum?: string | null, couleur?: string }} ElectronEvent */
/** @typedef {ElectronEvent & { start: number }} QueuedElectron */
/** @typedef {{ electrons: QueuedElectron[], lastByKey: Map<string, number> }} ElectronQueue */
/** @typedef {Map<string, { retainedUntil: number }>} IgnitionMap */

/**
 * @param {number | string} base
 * @returns {DeliveriesState}
 */
export function createDeliveries(base) {
  return { base, credit: new Map(), msgs: new Map(), owing: [] };
}

/**
 * @param {DeliveriesState} state
 * @param {readonly { id: number, thread_id: number, who: string | null }[]} messageList
 */
export function recordMessages(state, messageList) {
  for (const m of messageList) {
    let l = state.msgs.get(m.thread_id);
    if (!l) { l = []; state.msgs.set(m.thread_id, l); }
    l.push({ id: m.id, who: m.who });
    if (l.length > ELECTRONS.memory) l.splice(0, l.length - ELECTRONS.memory);
  }
}

/**
 * @param {DeliveriesState} state
 * @param {readonly { who: string, thread_id: number, upto: number }[]} deliveries
 * @returns {Array<{ who: string, thread_id: number, n: number }>}
 */
export function recordDeliveries(state, deliveries) {
  /** @type {Array<{ who: string, thread_id: number, n: number }>} */
  const out = [];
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

/** @param {DeliveriesState} state @param {readonly { id: number, thread_id: number, who: string | null }[]} messageList @param {number} lands */
export function awaitDeliveries(state, messageList, lands) {
  const baseNum = Number(state.base);
  for (const m of messageList) {
    if (m.id > baseNum) state.owing.push({ id: m.id, thread_id: m.thread_id, who: m.who, from: lands, owed: null });
  }
  if (state.owing.length > ELECTRONS.memory) state.owing.splice(0, state.owing.length - ELECTRONS.memory);
}

/** @param {DeliveriesState} state @param {readonly QueuedElectron[]} electrons */
export function landDeliveries(state, electrons) {
  for (const x of electrons) {
    if (x.sens !== 'envoi' || x.mid == null) continue;
    for (const d of state.owing) if (d.id === x.mid) d.from = x.start + ELECTRONS.tripMs;
  }
}

/** @param {DeliveriesState} state @param {Map<number, { who: string, alias: string[] }[]>} takers @param {number} now @returns {Set<number>} */
export function waitingThreads(state, takers, now) {
  /** @type {Set<number>} */ const out = new Set();
  state.owing = state.owing.filter((d) => {
    const there = takers.get(d.thread_id);
    if (!there) return true;
    const received = (/** @type {{ who: string, alias: string[] }} */ t) => [t.who, ...t.alias]
      .some((key) => (state.credit.get(`${key}|${d.thread_id}`) ?? -Infinity) >= d.id);
    d.owed = new Set(there.filter((t) => t.who !== d.who && (!d.owed || d.owed.has(t.who)) && !received(t))
      .map((t) => t.who));
    if (d.owed.size && now >= d.from) out.add(d.thread_id);
    return d.owed.size > 0;
  });
  return out;
}

/** @param {number} now @param {boolean} [reduced] @returns {number} */
export function waitingPulse(now, reduced = false) {
  if (reduced) return 1;
  return 0.5 - 0.5 * Math.cos((now % ELECTRONS.battementMs) / ELECTRONS.battementMs * 2 * Math.PI);
}

// Humans have no thread receipts; arrival counts as delivery for linked threads (excluding own messages).
/**
 * @param {Iterable<{ __hum?: string | null, __tid?: number | null } | null | undefined>} links
 * @returns {Map<string, Set<number>>}
 */
export function humanParticipations(links) {
  /** @type {Map<string, Set<number>>} */
  const out = new Map();
  for (const l of links) {
    if (!l || !l.__hum || l.__tid == null) continue;
    let set = out.get(l.__hum);
    if (!set) { set = new Set(); out.set(l.__hum, set); }
    set.add(l.__tid);
  }
  return out;
}

/**
 * @param {readonly { thread_id: number, author?: string | null }[]} messageList
 * @param {Map<string, Set<number>>} participationList
 * @returns {Array<{ hum: string, thread_id: number, n: number }>}
 */
export function humanDeliveries(messageList, participationList) {
  /** @type {Map<string, { hum: string, thread_id: number, n: number }>} */
  const account = new Map();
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

/**
 * @returns {ElectronQueue}
 */
export function createQueue() {
  return { electrons: [], lastByKey: new Map() };
}

// Deliveries for a thread with a send in the same batch depart only after the first send arrives.
/**
 * @param {ElectronQueue} queue
 * @param {readonly ElectronEvent[]} eventList
 * @param {number} now
 * @returns {ElectronQueue}
 */
export function schedule(queue, eventList, now) {
  /** @type {Map<number, number>} */
  const arrival = new Map();
  /** @param {ElectronEvent} e @param {number} floorValue */
  const place = (e, floorValue) => {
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
  /** @type {ElectronEvent[]} */
  const deliveries = [];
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

const soften = (/** @type {number} */ x) => (x < 0.5 ? 2 * x * x : 1 - 2 * (1 - x) * (1 - x));

/**
 * @param {ElectronQueue} queue
 * @param {number} now
 * @param {{ reduced?: boolean }} [opts]
 * @returns {Array<QueuedElectron & { p: number, trainee: number[] }>}
 */
export function advance(queue, now, { reduced = false } = {}) {
  queue.electrons = queue.electrons.filter((x) => now < x.start + ELECTRONS.tripMs);
  /** @type {Array<QueuedElectron & { p: number, trainee: number[] }>} */
  const out = [];
  for (const x of queue.electrons) {
    if (now < x.start) continue;
    const t = (now - x.start) / ELECTRONS.tripMs;
    const pos = (/** @type {number} */ u) => { const q = soften(Math.max(0, Math.min(1, u))); return x.sens === 'livraison' ? 1 - q : q; };
    out.push({ ...x, p: reduced ? 0.5 : pos(t),
      trainee: reduced ? [] : Array.from({ length: ELECTRONS.trainee },
        (_, k) => pos(t - (k + 1) * ELECTRONS.pasTrainee)) });
  }
  return out;
}

// Strict ground truth: only light when workingServer is true; delay until delivery electron arrives.
export const IMPACT_LEAD_MS = 220;

/** @returns {IgnitionMap} */
export function createIgnition() { return new Map(); }

/**
 * @param {IgnitionMap} ignition
 * @param {string | null | undefined} nodeId
 * @param {number} departureMs
 * @param {number} [durationMs]
 * @param {{ alreadyWorking?: boolean }} [opts]
 */
export function recordDeliveryImpact(ignition, nodeId, departureMs, durationMs = ELECTRONS.tripMs,
  { alreadyWorking = false } = {}) {
  if (!nodeId || alreadyWorking) return;
  const retained = departureMs + durationMs - IMPACT_LEAD_MS;
  const previous = ignition.get(nodeId);
  ignition.set(nodeId, { retainedUntil: previous ? Math.min(previous.retainedUntil, retained) : retained });
}

/**
 * @param {IgnitionMap} ignition
 * @param {string | null | undefined} nodeId
 * @param {boolean} workingServer
 * @param {number} nowMs
 * @returns {boolean}
 */
export function workingSynced(ignition, nodeId, workingServer, nowMs) {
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
