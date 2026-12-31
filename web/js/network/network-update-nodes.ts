
import { lineKey, memberKeys, relayBook, relayOf, sessionKeys } from '../sessions/session-relays-pure.ts';
import { drawnHumanThreads, drawnThreadSessions } from './network-pure.ts';
import { dressThread } from './network-viz.ts';
import { linkSerie } from './network-arrival.ts';
import { graph } from './network-graph.ts';
import { humKey, sessKey } from './network-facts.ts';
import { nodeRadius, radiusHuman, threadRadius } from './network-sizes.ts';
import { sessionSceneColor } from './network-session-state.ts';
import type { UiOverviewSession, UiOverviewThread } from '../../../tests/front/types/api.generated.js';
import type { NodeHuman, NodeSession, SceneLink, SceneNode } from '../../../tests/front/types/network-scene.ts';
import type { ReadWindow } from './network-facts.ts';

export interface Build {
  nodes: SceneNode[];
  links: SceneLink[];
  sig: string[];
  lkeys: Set<string>;
}

export interface Telling {
  handle: string;
  name?: string;
  display_name?: string;
  messages?: number;
  invite?: boolean;
  teammate?: boolean;
  teams?: unknown;
  presence?: unknown;
  last_message_at?: string | null;
  last_message_since_s?: number | null;
  has_machine?: boolean;
  teamThreadIds?: number[];
  thread_id?: number | null;
  threads?: Array<{ thread_id?: number; member?: boolean; messages?: number; series?: number[] | null }> | null;
}

export interface Teammates {
  teammates: Array<{ handle: string }>;
  b2Model: unknown;
  teammateTeamsByHandle: Map<string, unknown>;
  teammateThreadsByHandle: Map<string, Set<number>>;
  teammateHasMachineByHandle: Map<string, boolean>;
  teammatePeerNameByHandle: Map<string, string>;
  teammatePresenceByHandle: Map<string, unknown>;
  teammateLastMessageByHandle: Map<string, { at: string | null; sinceS: number | null }>;
}

export function newBuild(): Build {
  return { nodes: [], links: [], sig: [], lkeys: new Set() };
}

export function buildSessions(
  R: { sessions: UiOverviewSession[]; threadList: Array<UiOverviewThread & { partage?: UiOverviewThread['sharing'] }>; isReplay?: boolean; b2Model?: unknown },
  B: Build,
) {
  const { sessions, threadList, isReplay, b2Model } = R;
  const { nodes, sig } = B;
  const drawn: { s: NodeSession; node: SceneNode }[] = [];
  const openSharedCodes = new Set();
  if (b2Model) {
    for (const t of threadList) {
      if (t.state !== 'open') continue;
      const sh = t.sharing || t.partage;
      const teamId = t.team_id ?? (sh && sh.team && sh.team.id) ?? null;
      if (!sh && teamId == null) continue;
      for (const p of drawnThreadSessions(t, isReplay)) if (p && p.code) openSharedCodes.add(lineKey(p));
      for (const key of memberKeys(t)) openSharedCodes.add(key);
    }
  }
  graph.byHum = new Map();
  for (const s of sessions) {
    const key = sessKey(s);
    sig.push(key);
    let n = graph.nodes.get(key);
    if (!n) { n = { id: key }; graph.nodes.set(key, n); }
    n.sess = s;
    n.fil = null;
    n.msgs = s.messages;
    n.__inOpenSharedThread = sessionKeys(s).some((k) => openSharedCodes.has(k));
    nodes.push(n);
    drawn.push({ s, node: n });
    const v = graph.aviz.get(key);
    if (v) {
      v.base = nodeRadius(n);
      // Reset painted state so peindreSession applies current agent or unreachable color.
      v.sph.userData.col = sessionSceneColor(s);
      v.etatPeint = null;
    }
  }
  // Former relays resolve to their live session node so late deliveries attach.
  graph.find = relayBook(drawn, (entry) => relayOf(entry.s)).find;
}

export function buildThreads(R: { w: ReadWindow; threadList: UiOverviewThread[]; isReplay?: boolean }, B: Build) {
  const { w, threadList, isReplay } = R;
  const { nodes, links, sig, lkeys } = B;
  for (const t of threadList) {
    const key = 't:' + t.id;
    sig.push(key);
    let n = graph.nodes.get(key);
    if (!n) { n = { id: key }; graph.nodes.set(key, n); }
    n.fil = t;
    n.sess = null;
    nodes.push(n);
    const tv = graph.tviz.get(key);
    if (tv) { tv.base = threadRadius(n); dressThread(tv); }
    for (const p of drawnThreadSessions(t, isReplay)) {
      const A = graph.find(p.session_id, p.code)?.node;
      if (!A) continue;
      const lkey = `t${t.id}|${A.id}`;
      lkeys.add(lkey);
      sig.push(lkey);
      let o = graph.links.get(lkey);
      if (!o) { o = {} as SceneLink; graph.links.set(lkey, o); }
      o.source = A;
      o.target = n;
      o.__tid = t.id;
      o.__code = p.code;
      o.msgs = p.messages;
      o.recents = p.recent || 0;
      o.membre = false;
      linkSerie(o, p.series);
      links.push(o);
    }
    for (const [rank, code] of (t.members || []).entries()) {
      const A = graph.find(t.member_session_ids?.[rank], code)?.node;
      if (!A) continue;
      const lkey = `t${t.id}|${A.id}`;
      if (lkeys.has(lkey)) continue;
      lkeys.add(lkey);
      sig.push(lkey);
      let o = graph.links.get(lkey);
      if (!o) { o = {} as SceneLink; graph.links.set(lkey, o); }
      Object.assign(o, { source: A, target: n, __tid: t.id, __code: code, msgs: 0, recents: 0,
        membre: true, series: null });
      links.push(o);
    }
  }
}

export function buildHumans(
  R: { w: ReadWindow; threadList: UiOverviewThread[]; isReplay?: boolean },
  B: Build,
  M: Teammates,
  telling: Telling[],
) {
  const { w, threadList, isReplay } = R;
  const { nodes, links, sig, lkeys } = B;
  const { teammateTeamsByHandle, teammateThreadsByHandle, teammateHasMachineByHandle,
    teammatePeerNameByHandle, teammatePresenceByHandle, teammateLastMessageByHandle } = M;
  const humanSerie = new Map<string, number[]>();
  for (const t of threadList) {
    for (const p of t.humans || []) if (p.series) humanSerie.set(`${t.id}|${p.handle}`, p.series);
  }

  for (const x of telling) {
    const key = humKey(x);
    sig.push(key);
    let n = graph.nodes.get(key);
    if (!n) { n = { id: key }; graph.nodes.set(key, n); }
    n.humain = x as unknown as NodeHuman;
    n.invite = !!x.invite;
    n.teammate = Boolean(x.teammate || teammateTeamsByHandle.has(x.handle));
    n.peerName = teammatePeerNameByHandle.get(x.handle) || x.display_name || x.name || null;
    n.teams = (x.teams || teammateTeamsByHandle.get(x.handle) || null) as SceneNode['teams'];
    n.presence = (x.presence || teammatePresenceByHandle.get(x.handle) || null) as SceneNode['presence'];
    const tmLast = teammateLastMessageByHandle.get(x.handle);
    n.last_message_at = x.last_message_at ?? (tmLast ? tmLast.at : null);
    n.last_message_since_s = x.last_message_since_s ?? (tmLast ? tmLast.sinceS : null);
    n.has_machine = x.has_machine !== undefined ? x.has_machine
      : (teammateHasMachineByHandle.has(x.handle) ? teammateHasMachineByHandle.get(x.handle) : true);
    n.sess = null;
    n.fil = null;
    n.msgs = x.messages || 0;
    nodes.push(n);
    graph.byHum.set(x.handle, { x: x as unknown as NodeHuman, node: n });
    const v = graph.hviz.get(key);
    if (v) {
      v.base = radiusHuman(n);
    }
    // Hide left threads live (`member` false); keep history in replay.
    for (const p of drawnHumanThreads(x, isReplay)) {
      const T = graph.nodes.get('t:' + p.thread_id);
      if (!T || !T.fil) continue;
      const lkey = `t${p.thread_id}|${key}`;
      lkeys.add(lkey);
      sig.push(lkey);
      let o = graph.links.get(lkey);
      if (!o) { o = {} as SceneLink; graph.links.set(lkey, o); }
      o.source = n;
      o.target = T;
      o.__tid = p.thread_id;
      o.__hum = x.handle;
      o.msgs = p.messages;
      o.recents = 0;
      o.membre = false;
      linkSerie(o, p.series || humanSerie.get(`${p.thread_id}|${x.handle}`));
      links.push(o);
    }
    const tmThreadIds = x.teamThreadIds || (teammateThreadsByHandle.has(x.handle) ? [...(teammateThreadsByHandle.get(x.handle) || [])] : []);
    for (const tid of tmThreadIds) {
      const T = graph.nodes.get('t:' + tid);
      const lkey = `t${tid}|${key}`;
      if (!T || !T.fil || lkeys.has(lkey)) continue;
      lkeys.add(lkey);
      sig.push(lkey);
      let o = graph.links.get(lkey);
      if (!o) { o = {} as SceneLink; graph.links.set(lkey, o); }
      Object.assign(o, { source: n, target: T, __tid: tid, __hum: x.handle, msgs: 0, recents: 0,
        membre: true, series: null });
      links.push(o);
    }
    if (x.invite && x.thread_id != null) {
      const T = graph.nodes.get('t:' + x.thread_id);
      const lkey = `t${x.thread_id}|${key}`;
      if (T && T.fil && !lkeys.has(lkey)) {
        lkeys.add(lkey);
        sig.push(lkey);
        let o = graph.links.get(lkey);
        if (!o) { o = {} as SceneLink; graph.links.set(lkey, o); }
        Object.assign(o, { source: n, target: T, __tid: x.thread_id, __hum: x.handle, msgs: 0, recents: 0,
          membre: true, series: null });
        links.push(o);
      }
    }
  }
}

export function buildMuteHumans(R: { threadList: UiOverviewThread[] }, B: Build) {
  const { threadList } = R;
  const { links, sig, lkeys } = B;
  for (const t of threadList) {
    const T = graph.nodes.get('t:' + t.id);
    for (const hm of t.human_members || []) {
      const H = graph.nodes.get(humKey(hm));
      if (!T || !H) continue;
      const lkey = `t${t.id}|${H.id}`;
      if (lkeys.has(lkey)) continue;
      lkeys.add(lkey);
      sig.push(lkey);
      let o = graph.links.get(lkey);
      if (!o) { o = {} as SceneLink; graph.links.set(lkey, o); }
      Object.assign(o, { source: H, target: T, __tid: t.id, __hum: hm.handle, msgs: 0, recents: 0,
        membre: true, series: null });
      links.push(o);
    }
  }
}
