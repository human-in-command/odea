
import { refKey } from '../sessions/session-relays-pure.ts';
import { $ } from '../core/core.ts';
import { ELECTRONS, advance, awaitDeliveries, createDeliveries, humanDeliveries, humanParticipations, landDeliveries, mustReread, recordDeliveries, recordDeliveryImpact, recordMessages, retain, schedule, startBase, takeBack, waitingPulse, waitingThreads } from './network-pure.ts';
import { REDUCED } from './network-palette.ts';
import { replayCut } from './network-timeline.ts';
import { drawCircuitMessages } from './network-circuit-threads.ts';
import { getSceneCtx, graph as sharedGraph } from './network-graph.ts';
import { nodeWorks } from './network-session-state.ts';
import { readActivity } from '../activity/activity.ts';
import { threadLinks } from '../threads/share-pure.ts';
import { tracking } from './network-tracking.ts';
import { isHibernatedSession } from '../sessions/warm-hibernate-pure.ts';
import type { UiRecentResponse } from '../../../tests/front/types/api.generated.js';
import type { ElectronEvent, PendingElectronEvent } from './network-electrons-pure.ts';
import type { SceneNode, SceneSession } from './network-facts.ts';

interface ElectronsNode {
  id: string;
  sess?: SceneSession | null;
  fil?: { id: number } | null;
  humain?: { active?: boolean } | null;
  invite?: boolean;
}
interface ElectronsLink {
  source: ElectronsNode & { x?: number };
  target: ElectronsNode;
  __tid?: number;
  __hum?: string | null;
}
interface ElectronsGraph {
  nodes: Map<string, ElectronsNode>;
  links: Map<string, ElectronsLink>;
  find: (number: number | null | undefined, code: string) => { node: ElectronsNode } | undefined;
  byHum: Map<string, { node: ElectronsNode }>;
  invites?: Array<{ active?: boolean; thread_id?: number }>;
}

const graph = sharedGraph as unknown as ElectronsGraph;

// Cap electrons per delivery burst at 5.
const ELECTRONS_BY_DELIVERY = 5;

const isGuestAgentType = (t: string | null | undefined): boolean => t === 'guest';

function threadWithGuest(tid: number): boolean {
  return (graph.invites || []).some((x) => Boolean(x.active) && x.thread_id === tid);
}

function codeNode(code: string | null | undefined, number?: number | null): ElectronsNode | null {
  const e = code ? graph.find(number, code) : null;
  return e ? e.node : null;
}

function resolveLink(e: PendingElectronEvent): string | null {
  const node = e.hum ? (graph.byHum.get(e.hum) || {}).node : codeNode(e.code, e.session_id);
  if (!node) return null;
  const key = `t${e.threadId}|${node.id}`;
  const l = graph.links.get(key);
  return l && l.source && l.source.x !== undefined ? key : null;
}

// Cold read (resumption) replays only recent seconds and resets delivery tracking.
export function networkActivity(rawR: UiRecentResponse | null | undefined, resumption: boolean) {
  const r = rawR;
  if (!r) return;
  getSceneCtx().noteRecentUnread(r.unread);
  const items = r.items || [];
  if (resumption || !tracking.deliveries) tracking.deliveries = createDeliveries(startBase({ items, last_id: r.last_id }));
  const events: PendingElectronEvent[] = [];
  const external: ElectronEvent[] = [];
  const arrived = items.map((m) => {
    const n = m.session_code ? codeNode(m.session_code, m.session_id) : null;
    return { id: m.id, thread_id: m.thread_id, system: m.kind === 'system',
      who: m.session_code ? (n ? n.id : `c:${refKey(m.session_id, m.session_code)}`) : null };
  });
  recordMessages(tracking.deliveries, arrived);
  for (const m of items) {
    // External agents have no local handle; emit on local liaison links to that thread.
    if (m.external) {
      for (const key of threadLinks(graph.links.keys(), m.thread_id)) {
        const l = graph.links.get(key);
        if (l && l.source && l.source.x !== undefined) {
          external.push({ lien: key, threadId: m.thread_id, mid: m.id, sens: 'envoi', invite: threadWithGuest(m.thread_id) });
        }
      }
      continue;
    }
    const inv = isGuestAgentType(m.agent_type) || threadWithGuest(m.thread_id);
    events.push(m.session_code ? { threadId: m.thread_id, mid: m.id, code: m.session_code, session_id: m.session_id, sens: 'envoi', invite: inv }
      : { threadId: m.thread_id, mid: m.id, hum: m.handle, sens: 'envoi', invite: inv });
  }
  const reached = (r.deliveries || []).map((x) => {
    const n = codeNode(x.session_code, x.session_id);
    return { who: n ? n.id : `c:${refKey(x.session_id, x.session_code)}`, thread_id: x.thread_id, upto: x.upto,
      code: x.session_code, session_id: x.session_id };
  });
  const delivered = recordDeliveries(tracking.deliveries, reached);
  const readerOf = new Map(reached.map((x) => [x.who, x]));
  for (const x of delivered) {
    for (let i = 0; i < Math.min(x.n, ELECTRONS_BY_DELIVERY); i++) {
      events.push({ threadId: x.thread_id, code: readerOf.get(x.who)?.code, session_id: readerOf.get(x.who)?.session_id, sens: 'livraison', invite: threadWithGuest(x.thread_id) });
    }
  }
  // Mirror thread messages to participating humans; closed-gateway guests receive none.
  const atTheHumans = humanDeliveries(items.map((m) => ({ thread_id: m.thread_id,
    author: !m.session_code && !m.external ? m.handle : null })),
  humanParticipations([...graph.links.values()].filter((l) => !(l.source && l.source.invite
    && !(l.source.humain || {}).active))));
  for (const x of atTheHumans) {
    for (let i = 0; i < Math.min(x.n, ELECTRONS_BY_DELIVERY); i++) {
      events.push({ threadId: x.thread_id, hum: x.hum, sens: 'livraison', invite: threadWithGuest(x.thread_id) });
    }
  }
  const now = Date.now();
  const ready: ElectronEvent[] = [...external];
  const absents: PendingElectronEvent[] = [];
  for (const e of events) {
    const link = resolveLink(e);
    if (link) ready.push({ ...e, lien: link }); else absents.push(e);
  }
  const beforeIdx = tracking.file.electrons.length;
  schedule(tracking.file, ready, now);
  awaitDeliveries(tracking.deliveries, arrived.filter((m) => !m.system), now + ELECTRONS.tripMs);
  landDeliveries(tracking.deliveries, tracking.file.electrons.slice(beforeIdx));
  saveImpacts(beforeIdx, now, resumption);
  if (absents.length) {
    retain(tracking.waiter, absents, now);
    if (mustReread(tracking.relecture, true, now)) getSceneCtx().loadNetwork();
  }
}

function saveImpacts(sinceIdx: number, now: number, resumption: boolean) {
  if (resumption) return;
  let impactNext: number | null = null;
  for (let i = sinceIdx; i < tracking.file.electrons.length; i++) {
    const x = tracking.file.electrons[i];
    if (x.sens !== 'livraison' || !x.code) continue;
    const node = codeNode(x.code, x.session_id);
    if (!node || !node.sess) continue;
    recordDeliveryImpact(tracking.allumage, node.id, x.start, ELECTRONS.tripMs, {
      alreadyWorking: nodeWorks(node as unknown as SceneNode, now),
    });
    const imp = x.start + ELECTRONS.tripMs;
    if (impactNext === null || imp < impactNext) impactNext = imp;
  }
  if (impactNext !== null) {
    setTimeout(() => { if (!document.hidden) readActivity({ delayMs: 5000 }); },
      Math.max(200, impactNext - now));
  }
}

export function resumeElectrons() {
  const now = Date.now();
  const ready = takeBack(tracking.waiter, resolveLink, now);
  if (ready.length) {
    const beforeIdx = tracking.file.electrons.length;
    schedule(tracking.file, ready, now);
    if (tracking.deliveries) landDeliveries(tracking.deliveries, tracking.file.electrons.slice(beforeIdx));
    saveImpacts(beforeIdx, now, false);
  }
}

function takers(): Map<number, { who: string; alias: string[] }[]> {
  const out = new Map<number, { who: string; alias: string[] }[]>();
  for (const n of graph.nodes.values()) if (n.fil) out.set(n.fil.id, []);
  for (const { source, __tid: tid } of graph.links.values()) {
    const s = source.sess;
    if (!s || s.is_mine === false || s.state === 'ended' || isHibernatedSession(s) || tid == null) continue;
    const list = out.get(tid);
    if (!list) continue;
    list.push({ who: source.id,
      alias: [...[s.session_id, ...(s.handoff_session_ids || [])].map((n) => `c:#${n}`),
        ...[s.code, ...(s.handoff_codes || [])].map((c) => `c:${c}`)] });
  }
  return out;
}

export function drawElectrons() {
  const now = Date.now();
  const activeOnes = advance(tracking.file, now, { reduced: REDUCED });
  const owed = tracking.deliveries?.owing.length ? waitingThreads(tracking.deliveries, takers(), now) : new Set<number>();
  // Suppress live electrons during historical timeline replay.
  const replay = replayCut() !== null;
  drawCircuitMessages(replay ? [] : activeOnes, replay ? [] : [...owed].map((tid) => ({
    thread: `t:${tid}`, invite: threadWithGuest(tid) })), waitingPulse(now, REDUCED));
}
