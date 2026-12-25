// @ts-check
/*
 * Odea v2 — network-electrons-pure.js: the electrons that carry the messages between the lines: their look, the queue that spaces them, their advance, and the causal synchronization that lights a column only when the connector really confirms the model is working. Layer 0.
 *
 * Pure logic: neither DOM nor network.
 */

// -- the electrons ---------------------------------------------------------------------
//
// The user's decision: electrons travel on the session–thread lines, both ways: from the
// session to the thread when it sends, from the thread to the session when a message is
// delivered to it. "If I watch and a message left in the last three seconds, I see it": each
// electron makes a slow trip (tripMs), and only one electron travels at a time per line and
// direction — the next leaves when the previous arrives. What follows is the scheduling; the
// scene only draws.

export const ELECTRONS = {
  tripMs: 3200,        // one trip: visible at least ~3 s; the next electron of the same
                        // line and direction leaves when this one arrives
  maxWaitMs: 15000,     // beyond this wait, an electron is abandoned (never grouped)
  trainee: 4,           // trail points behind the electron
  pasTrainee: 0.035,    // their spacing, as a fraction of the trip
  memory: 400,         // messages kept per thread (to count deliveries)
  battementMs: 1800,
  relectureMs: 4000,    // debounce of the graph reread
  attenteTraitMs: 25000, // an electron waits for its line at most this long
};

/**
 * The light of electrons (the user wanted much more luminous). Everything is set here;
 * duration and scheduling are in ELECTRONS. Sizes in screen pixels (radii), opacities 0 to
 * 1.
 */
export const LIGHT = {
  coeurPx: 4,            // radius of the head core (before: 3, then 6; −1/3 at the user's
                         // request)
  coreMinUnit: 1.75,     // core floor, in scene units (before: 1.6)
  coeurBlanc: 0.7,       // share of --text mixed into the core color (0: pure color)
  coeurOpacite: 1,       // opacity of the head core (before: 0.95)
  traineeCoeur: 0.9,     // core opacity at the first trail point (before: 0.44)
  traineeFondu: 0.6,     // share of that opacity lost by the tail
  traineeRetrait: 0.13,  // radius lost per trail point (before: 0.16)
  haloPx: 20,            // radius of the additive head glow (30 −1/3 at the user's request)
  haloMinUnit: 3.3,      // glow floor, in scene units
  haloOpacite: 0.95,     // intensity of the head glow
  haloTrainee: 0.7,      // glow intensity at the first trail point
  haloRetrait: 0.17,     // glow radius lost per trail point
  haloCoeur: 0.55,       // the heart of the glow gradient: share of the radius at full
                         // intensity
};

/**
 * The look of point `k` (0: the head, 1..n: the trail, n = `trainee`).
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
 * Tracking of deliveries: `base`, the last message known when the view opened (nothing
 * earlier is replayed); `credit`, per session and thread, the last message already counted
 * delivered; `msgs`, messages seen per thread ({id, who}: `who` identifies the author as
 * delivery identifies the session (the node), or null for a human).
 * @param {number | string} base
 * @returns {DeliveriesState}
 */
export function createDeliveries(base) {
  return { base, credit: new Map(), msgs: new Map(), owing: [] };
}

/**
 * Keeps the arrived messages (`{id, thread_id, who}`), bounded per thread.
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
 * The deliveries (`{who, thread_id, upto}`: the session's receipt in the thread advanced to
 * `upto`) that bring at least one message from another since the previous receipt: `[{who,
 * thread_id, n}]`. A reread or late receipt returns nothing.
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

// A message arrived in a thread where a human takes part also goes back up to their node. A
// human has no thread receipt: the arrival of the message counts as delivery. They take part
// when the graph carries a line between them and the thread (they wrote there over the
// period, or are a mute member); their own message does not come back to them.

/**
 * The threads of each human, read from the graph lines (`__hum`, `__tid`): Map handle -> Set
 * of thread_id.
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
 * The deliveries to humans (`{thread_id, author}`: `author`, the handle of the human who
 * wrote, else null): `[{hum, thread_id, n}]`, n messages of others than them in a thread
 * they take part in.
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
 * The electron queue: `electrons` ({lien, sens, start, ...}), and per line and direction the
 * start of the last scheduled.
 * @returns {ElectronQueue}
 */
export function createQueue() {
  return { electrons: [], lastByKey: new Map() };
}

/**
 * Schedules an electron per event (`{lien, sens: 'envoi'|'livraison', threadId?, ...}`: the rest
 * is kept as is): it leaves at `now`, or `tripMs` after the previous of the same line and
 * direction. The next electron leaves when the previous arrives (its start + tripMs).
 * A new electron that would have to wait longer than `maxWaitMs` is abandoned (not drawn, never grouped with another).
 *
 *  Two stages. Within a single call, a delivery of a thread that also has a send there only
 *  leaves when the first of those sends reaches the thread (its start + `tripMs`); the
 *  maximum wait then counts from that arrival. A delivery without a send of its thread in
 *  the call leaves as before. Returns the queue.
 * @param {ElectronQueue} queue
 * @param {readonly ElectronEvent[]} eventList
 * @param {number} now
 * @returns {ElectronQueue}
 */
export function schedule(queue, eventList, now) {
  /** @type {Map<number, number>} */
  const arrival = new Map(); // thread -> arrival of the first scheduled send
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
  // sends first, then deliveries (distinct keys: direction included)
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
 * The electrons visible at `now`, and removal of finished trips. `p`: the position on the
 * line, 0 session side (source), 1 thread side (target): a send goes 0 to 1, a delivery 1 to
 * 0; `trainee`: the points behind it. In reduced motion: still in the middle, without trail.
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

// -- causal synchronization electron -> real lighting of a column ------------------
//
// Strict ground-truth rule: a column only lights up if the connector really confirms the
// model is working (`workingServer === true`; never optimistic lighting: if credit is
// gone or the turn does not start, the column must stay off). Only visual effect: if the
// server already knows the turn started while the delivery electron is still in flight to a
// session that was at rest, we wait for the electron to touch the column so as not to light
// it before the message arrives.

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
