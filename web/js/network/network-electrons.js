/*
 * Odea v2 — the user's interface, network-electrons.js:
 * the electrons of the Network view: what really travels on the session–thread lines (a
 * message written or delivered), read from the activity, scheduled, resolved to a line and
 * handed to the lines to light. Writes the delivery state of `tracking` (network-tracking.js).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { noteForestMessages } from './network-forest-time.js';
import { $ } from '../core/core.js';
import { ELECTRONS, advance, awaitDeliveries, createDeliveries, humanDeliveries, humanParticipations, landDeliveries, mustReread, recordDeliveries, recordDeliveryImpact, recordMessages, retain, schedule, startBase, takeBack, waitingPulse, waitingThreads } from './network-pure.js';
import { REDUCED } from './network-palette.js';
import { replayCut } from './network-timeline.js';
import { drawCityMessages } from './network-city-threads.js';
import { getSceneCtx, graph } from './network-graph.js';
import { nodeWorks } from './network-session-state.js';
import { readActivity } from '../activity/activity.js';
import { threadLinks } from '../threads/share-pure.js';
import { tracking } from './network-tracking.js';
import { isHibernatedSession } from '../sessions/warm-hibernate-pure.js';

// -- electrons ----------------------------------------------
//
// The user's decision: what really happens travels on the session–thread lines, both ways. A
// written message leaves from its author (session or human, in their color) toward the
// thread; a message delivered to a session (its thread receipt advances, `thread_receipts`)
// leaves from the thread toward it, in `--text`; it also goes back to a human taking part in
// the thread. Scheduling (slow trip, offset bursts, waiting for a new line, reread debounce)
// is pure, in network-pure.js; here, line resolution.

const ELECTRONS_BY_DELIVERY = 5; // a delivery of n messages: n electrons, at most 5

/** Gateway guest agent types accepted across v2/v3 payloads. */
const isGuestAgentType = (t) => t === 'guest';

/**
 * a gateway guest is in this thread (their gateway is active): what enters and leaves
 * reaches them: in amber.
 */
function threadWithGuest(/** @type {number} */ tid) {
  return (graph.invites || []).some((x) => x.active && x.thread_id === tid);
}

function codeNode(/** @type {string|null|undefined} */ code) {
  const e = code ? graph.byCode.get(code) : null;
  return e ? e.node : null;
}

/** The key of an event's line, if it can be drawn now. */
function resolveLink(e) {
  const node = e.hum ? (graph.byHum.get(e.hum) || {}).node : codeNode(e.code);
  if (!node) return null;
  const key = `t${e.fil}|${node.id}`;
  const l = graph.links.get(key);
  return l && l.source && l.source.x !== undefined ? key : null;
}

/**
 * A read of `/api/v3/ui/recent`: messages send an electron from their author to the thread,
 * deliveries from the thread to the session. A missing line (session or thread not yet in
 * the graph) rereads the view right away; the electron waits for the new line. `reprise`:
 * cold read (entering the view, returning from a hidden page): it only carries the last
 * seconds, replayed; delivery tracking restarts from there.
 */
export function networkActivity(rawR, resumption) {
  const r = rawR;
  if (!r) return;
  getSceneCtx().noteRecentUnread(r.unread);
  if (resumption || !tracking.deliveries) tracking.deliveries = createDeliveries(startBase(r));
  noteForestMessages(r.items);
  const events = [];
  const external = []; // sends whose line is already resolved (same scheduling)
  const arrived = r.items.map((m) => {
    const n = m.session_code ? codeNode(m.session_code) : null;
    return { id: m.id, thread_id: m.thread_id, system: m.kind === 'system',
      who: m.session_code ? (n ? n.id : `c:${m.session_code}`) : null };
  });
  recordMessages(tracking.deliveries, arrived);
  for (const m of r.items) {
    // the message of someone else's agent (shared thread) arrives without a handle: the
    // electron leaves on my liaison's line to that thread.
    if (m.external) {
      for (const key of threadLinks(graph.links.keys(), m.thread_id)) {
        const l = graph.links.get(key);
        if (l && l.source && l.source.x !== undefined) {
          external.push({ lien: key, fil: m.thread_id, mid: m.id, sens: 'envoi', invite: threadWithGuest(m.thread_id) });
        }
      }
      continue;
    }
    const inv = isGuestAgentType(m.agent_type) || threadWithGuest(m.thread_id);
    events.push(m.session_code ? { fil: m.thread_id, mid: m.id, code: m.session_code, sens: 'envoi', invite: inv }
      : { fil: m.thread_id, mid: m.id, hum: m.handle, sens: 'envoi', invite: inv });
  }
  const delivered = recordDeliveries(tracking.deliveries, (r.deliveries || []).map((x) => {
    const n = codeNode(x.session_code);
    return { who: n ? n.id : `c:${x.session_code}`, thread_id: x.thread_id, upto: x.upto,
      code: x.session_code };
  }));
  const codeOf = new Map((r.deliveries || []).map((x) => {
    const n = codeNode(x.session_code);
    return [n ? n.id : `c:${x.session_code}`, x.session_code];
  }));
  for (const x of delivered) {
    for (let i = 0; i < Math.min(x.n, ELECTRONS_BY_DELIVERY); i++) {
      events.push({ fil: x.thread_id, code: codeOf.get(x.who), sens: 'livraison', invite: threadWithGuest(x.thread_id) });
    }
  }
  // a message in a thread a human takes part in (human–thread line) also goes back to their
  // node; their own does not come back to them.
  const atTheHumans = humanDeliveries(r.items.map((m) => ({ thread_id: m.thread_id,
    auteur: !m.session_code && !m.external ? m.handle : null })),
  // a guest whose gateway is closed receives nothing any more.
  humanParticipations([...graph.links.values()].filter((l) => !(l.source && l.source.invite
    && !(l.source.humain || {}).active))));
  for (const x of atTheHumans) {
    for (let i = 0; i < Math.min(x.n, ELECTRONS_BY_DELIVERY); i++) {
      events.push({ fil: x.thread_id, hum: x.hum, sens: 'livraison', invite: threadWithGuest(x.thread_id) });
    }
  }
  const now = Date.now();
  const ready = /** @type {any[]} */ ([...external]);
  const absents = [];
  for (const e of events) {
    const link = resolveLink(e);
    if (link) ready.push({ ...e, lien: link }); else absents.push(e);
  }
  const beforeIdx = tracking.file.electrons.length;
  schedule(tracking.file, ready, now);
  awaitDeliveries(tracking.deliveries, arrived.filter((/** @type {{system: boolean}} */ m) => !m.system), now + ELECTRONS.tripMs);
  landDeliveries(tracking.deliveries, tracking.file.electrons.slice(beforeIdx));
  saveImpacts(beforeIdx, now, resumption);
  if (absents.length) {
    retain(tracking.attente, absents, now);
    if (mustReread(tracking.relecture, true, now)) getSceneCtx().loadNetwork();
  }
}

/**
 * synchronizes column lighting with the impact of newly scheduled delivery electrons and
 * rereads activity on their arrival.
 */
function saveImpacts(sinceIdx, now, resumption) {
  if (resumption) return;
  let impactNext = null;
  for (let i = sinceIdx; i < tracking.file.electrons.length; i++) {
    const x = tracking.file.electrons[i];
    if (x.sens !== 'livraison' || !x.code) continue;
    const node = codeNode(x.code);
    if (!node || !node.sess) continue;
    recordDeliveryImpact(tracking.allumage, node.id, x.debut, ELECTRONS.tripMs, {
      dejaAuTravail: nodeWorks(node, now),
    });
    const imp = x.debut + ELECTRONS.tripMs;
    if (impactNext === null || imp < impactNext) impactNext = imp;
  }
  if (impactNext !== null) {
    setTimeout(() => { if (!document.hidden) readActivity({ delayMs: 5000 }); },
      Math.max(200, impactNext - now));
  }
}

/** Electrons that were waiting for their line: after each rebuild. */
export function resumeElectrons() {
  const now = Date.now();
  const ready = takeBack(tracking.attente, resolveLink, now);
  if (ready.length) {
    const beforeIdx = tracking.file.electrons.length;
    schedule(tracking.file, ready, now);
    if (tracking.deliveries) landDeliveries(tracking.deliveries, tracking.file.electrons.slice(beforeIdx));
    saveImpacts(beforeIdx, now, false);
  }
}

function takers() {
  /** @type {Map<number, {who: string, alias: string[]}[]>} */
  const out = new Map();
  for (const n of graph.nodes.values()) if (n.fil) out.set(n.fil.id, []);
  for (const { source, __tid: tid } of graph.links.values()) {
    const s = source.sess;
    if (!s || s.is_mine === false || s.state === 'ended' || isHibernatedSession(s) || !out.has(tid)) continue;
    out.get(tid).push({ who: source.id,
      alias: [s.code, ...(s.handoff_codes || [])].map((/** @type {string} */ c) => `c:${c}`) });
  }
  return out;
}

/** The messages en route: the lines they travel light up (network-city-threads.js). */
export function drawElectrons() {
  const now = Date.now();
  const activeOnes = advance(tracking.file, now, { reduit: REDUCED });
  const owed = tracking.deliveries?.owing.length ? waitingThreads(tracking.deliveries, takers(), now) : new Set();
  // electrons say the live; during a replay, they do not pass over a past scene.
  const replay = replayCut() !== null;
  drawCityMessages(replay ? [] : activeOnes, replay ? [] : [...owed].map((tid) => ({
    thread: `t:${tid}`, invite: threadWithGuest(tid) })), waitingPulse(now, REDUCED));
}
