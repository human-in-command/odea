
import { drawnHumanThreads, drawnThreadSessions } from './network-pure.ts';
import { dressThread } from './network-viz.ts';
import { linkSerie } from './network-arrival.js';
import { graph } from './network-graph.ts';
import { humKey, sessKey } from './network-facts.js';
import { nodeRadius, radiusHuman, threadRadius } from './network-sizes.js';
import { sessionSceneColor } from './network-session-state.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} UiSession */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThread} UiThread */
/** @typedef {import('./network-facts.js').ReadWindow} ReadWindow */
/** @typedef {import('./network-facts.js').SceneNode} SceneNode */
/** @typedef {import('./network-facts.js').SceneLink} SceneLink */
/** @typedef {{ nodes: SceneNode[], links: SceneLink[], sig: string[], lkeys: Set<string>, nodeOfCode: Map<string, SceneNode> }} Build */
/** @typedef {{ handle: string, name?: string, display_name?: string, messages?: number, invite?: boolean, teammate?: boolean, teams?: unknown, presence?: unknown, last_message_at?: string | null, last_message_since_s?: number | null, has_machine?: boolean, teamThreadIds?: number[], thread_id?: number | null, threads?: Array<{ thread_id?: number, member?: boolean, messages?: number, series?: number[] | null }> | null }} Telling */
/** @typedef {{ teammates: Array<{ handle: string }>, b2Model: unknown, teammateTeamsByHandle: Map<string, unknown>, teammateThreadsByHandle: Map<string, Set<number>>, teammateHasMachineByHandle: Map<string, boolean>, teammatePeerNameByHandle: Map<string, string>, teammatePresenceByHandle: Map<string, unknown>, teammateLastMessageByHandle: Map<string, { at: string | null, sinceS: number | null }> }} Teammates */

/** @returns {Build} */
export function newBuild() {
  return { nodes: [], links: [], sig: [], lkeys: new Set(), nodeOfCode: new Map() };
}

/**
 * @param {{ sessions: UiSession[], threadList: Array<UiThread & { partage?: UiThread['sharing'] }>, isReplay?: boolean, b2Model?: unknown }} R
 * @param {Build} B
 */
export function buildSessions(R, B) {
  const { sessions, threadList, isReplay, b2Model } = R;
  const { nodes, sig, nodeOfCode } = B;
  const openSharedCodes = new Set();
  if (b2Model) {
    for (const t of threadList) {
      if (t.state !== 'open') continue;
      const sh = t.sharing || t.partage;
      const teamId = t.team_id ?? (sh && sh.team && sh.team.id) ?? null;
      if (!sh && teamId == null) continue;
      for (const p of drawnThreadSessions(t, isReplay)) if (p && p.code) openSharedCodes.add(p.code);
      for (const code of t.members || []) if (code) openSharedCodes.add(code);
    }
  }
  graph.byCode = new Map();
  graph.byHum = new Map();
  for (const s of sessions) {
    const key = sessKey(s);
    sig.push(key);
    let n = graph.nodes.get(key);
    if (!n) { n = { id: key }; graph.nodes.set(key, n); }
    n.sess = s;
    n.fil = null;
    n.msgs = s.messages;
    n.__inOpenSharedThread = openSharedCodes.has(s.code);
    nodes.push(n);
    nodeOfCode.set(s.code, n);
    graph.byCode.set(s.code, { s, node: n });
    // Map folded handoff codes to their live session node so late deliveries attach.
    for (const c of s.handoff_codes || []) graph.byCode.set(c, { s, node: n });
    const v = graph.aviz.get(key);
    if (v) {
      v.base = nodeRadius(n);
      // Reset painted state so peindreSession applies current agent or unreachable color.
      v.sph.userData.col = sessionSceneColor(s);
      v.etatPeint = null;
    }
  }
}

/**
 * @param {{ w: ReadWindow, threadList: UiThread[], isReplay?: boolean }} R
 * @param {Build} B
 */
export function buildThreads(R, B) {
  const { w, threadList, isReplay } = R;
  const { nodes, links, sig, lkeys, nodeOfCode } = B;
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
      const A = nodeOfCode.get(p.code);
      if (!A) continue;
      const lkey = `t${t.id}|${A.id}`;
      lkeys.add(lkey);
      sig.push(lkey);
      let o = graph.links.get(lkey);
      if (!o) { o = /** @type {SceneLink} */ ({}); graph.links.set(lkey, o); }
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
    for (const code of t.members || []) {
      const A = nodeOfCode.get(code);
      if (!A) continue;
      const lkey = `t${t.id}|${A.id}`;
      if (lkeys.has(lkey)) continue;
      lkeys.add(lkey);
      sig.push(lkey);
      let o = graph.links.get(lkey);
      if (!o) { o = /** @type {SceneLink} */ ({}); graph.links.set(lkey, o); }
      Object.assign(o, { source: A, target: n, __tid: t.id, __code: code, msgs: 0, recents: 0,
        membre: true, series: null });
      links.push(o);
    }
  }
}

/**
 * @param {{ w: ReadWindow, threadList: UiThread[], isReplay?: boolean }} R
 * @param {Build} B
 * @param {Teammates} M
 * @param {Telling[]} telling
 */
export function buildHumans(R, B, M, telling) {
  const { w, threadList, isReplay } = R;
  const { nodes, links, sig, lkeys } = B;
  const { teammateTeamsByHandle, teammateThreadsByHandle, teammateHasMachineByHandle,
    teammatePeerNameByHandle, teammatePresenceByHandle, teammateLastMessageByHandle } = M;
  const humanSerie = new Map();
  for (const t of threadList) {
    for (const p of t.humans || []) if (p.series) humanSerie.set(`${t.id}|${p.handle}`, p.series);
  }

  for (const x of telling) {
    const key = humKey(x);
    sig.push(key);
    let n = graph.nodes.get(key);
    if (!n) { n = { id: key }; graph.nodes.set(key, n); }
    n.humain = /** @type {import('../../../tests/front/types/network-scene.js').NodeHuman} */ (x);
    n.invite = !!x.invite;
    n.teammate = Boolean(x.teammate || teammateTeamsByHandle.has(x.handle));
    n.peerName = teammatePeerNameByHandle.get(x.handle) || x.display_name || x.name || null;
    n.teams = /** @type {SceneNode['teams']} */ (x.teams || teammateTeamsByHandle.get(x.handle) || null);
    n.presence = /** @type {SceneNode['presence']} */ (x.presence || teammatePresenceByHandle.get(x.handle) || null);
    const tmLast = teammateLastMessageByHandle.get(x.handle);
    n.last_message_at = x.last_message_at ?? (tmLast ? tmLast.at : null);
    n.last_message_since_s = x.last_message_since_s ?? (tmLast ? tmLast.sinceS : null);
    n.has_machine = x.has_machine !== undefined ? x.has_machine
      : (teammateHasMachineByHandle.has(x.handle) ? teammateHasMachineByHandle.get(x.handle) : true);
    n.sess = null;
    n.fil = null;
    n.msgs = x.messages || 0;
    nodes.push(n);
    graph.byHum.set(x.handle, { x: /** @type {import('../../../tests/front/types/network-scene.js').NodeHuman} */ (x), node: n });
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
      if (!o) { o = /** @type {SceneLink} */ ({}); graph.links.set(lkey, o); }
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
      if (!o) { o = /** @type {SceneLink} */ ({}); graph.links.set(lkey, o); }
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
        if (!o) { o = /** @type {SceneLink} */ ({}); graph.links.set(lkey, o); }
        Object.assign(o, { source: n, target: T, __tid: x.thread_id, __hum: x.handle, msgs: 0, recents: 0,
          membre: true, series: null });
        links.push(o);
      }
    }
  }
}

/**
 * @param {{ threadList: UiThread[] }} R
 * @param {Build} B
 */
export function buildMuteHumans(R, B) {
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
      if (!o) { o = /** @type {SceneLink} */ ({}); graph.links.set(lkey, o); }
      Object.assign(o, { source: H, target: T, __tid: t.id, __hum: hm.handle, msgs: 0, recents: 0,
        membre: true, series: null });
      links.push(o);
    }
  }
}
