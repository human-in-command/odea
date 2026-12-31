import { DA } from './network-style.ts';
import { THREAD_LIFT } from './network-circuit-threads-pure.ts';
import { footOf } from './network-circuit-bases-pure.ts';
import { theHuman } from './network-circuit-human.ts';
import { askBoard, standOf, threadNets } from './network-circuit-threads.ts';
import { CIRCUIT_HUMAN } from './network-circuit-tracks-pure.ts';
import { stepHeights } from './network-step-pure.ts';
import { G5_CAMERA, GLIDE_STEP_MS, repoG5 } from './network-g5-facts.ts';
import { CIRCUIT_HEIGHT, circuitWorkShare, writtenCounts } from './network-circuit-places-pure.ts';
import { circuitHeight, circuitRadius, tallestHeight } from './network-circuit-size-pure.ts';
import { isHibernatedSession, liveContextMetrics } from '../sessions/warm-hibernate-pure.ts';
import { G5, GLIDE, columnHead, layoutG5 } from './network-g5-pure.ts';
import { newlyMoved, travelsOf } from './network-g5-glide-pure.ts';
import type { EntryHuman, EntrySession, EntryThread, Rim, Settings, Sharing } from './network-g5-measures-pure.ts';
import { REDUCED } from './network-palette.ts';
import { replayCut } from './network-timeline.ts';
import { activeLayers } from './network-links.ts';
import { current } from '../shell/state.ts';
import { cancelTidy, forgetTidy, holdTidy, noteTidy, reorder, settleTidy } from './network-circuit-tidy.ts';
import { holdLayout, planSearchPending, planStatus } from './network-circuit-plan.ts';
import { frameView } from './network-frame.ts';
import { activeRedrawCause, recordNetworkRedraw, redrawNowMs, withRedrawCause, withoutCameraReframeTelemetry } from './network-redraw-telemetry.ts';
import { graph as sharedGraph } from './network-graph.ts';
import { periodSessions } from './network-view-state.ts';
import { sessKey } from './network-facts.ts';
import type { SceneNode, SceneSession } from './network-facts.ts';
import { rendered } from './network-renders.ts';
import { sessionWorks } from './network-session-state.ts';
import { updateIslands } from './network-islands.ts';
import type { Telling } from './network-update-nodes.ts';
import type { UiOverviewThread } from '../../../tests/front/types/api.generated.js';
import type { SceneNode as SceneNodeType } from '../../../tests/front/types/network-scene.ts';
import type { NetworkOverview } from './network-view-state.ts';

export type UiThread = UiOverviewThread;
export type G5Thread = UiThread & { partage?: UiThread['sharing'] };
export interface GNode {
  id: string;
  x: number; y: number; z: number;
  vx?: number; vy?: number; vz?: number;
  fx?: number | null; fy?: number | null; fz?: number | null;
  fil?: G5Thread | null;
  humain?: Telling | null;
  sess?: (SceneSession & {
    __then?: {
      works: boolean;
      pct?: number | null;
      context?: number | null;
      tokens?: number | null;
      unborn?: boolean;
    };
  }) | null;
  invite?: boolean; teammate?: boolean;
  peerName?: string;
  __humanWrote?: boolean; __absent?: boolean; __head?: boolean; __busy?: boolean;
  __rank?: number; __width?: number;
  __g5?: { x: number; y: number; z: number };
}
export interface SceneEntry {
  sessions: Array<EntrySession & { repo: string }>;
  threads: EntryThread[];
  humans: EntryHuman[];
  sharing?: Sharing | null;
  unseen?: EntrySession[];
}
export type Layout = ReturnType<typeof layoutG5>;
export interface ForceGraph { graphData: () => { nodes: GNode[] }; d3ReheatSimulation: () => void }
export type SceneGraph = Omit<typeof sharedGraph, 'G'> & {
  G: ForceGraph | null;
  humans?: Array<{ threads?: Array<{ thread_id?: number | null }> }>;
  b2Model?: Sharing | null;
  circuitTallest?: number;
  g5Memory?: Layout['memory'] | null;
  seats?: Layout['seats'];
  g5?: Layout;
  g5End?: () => Layout;
  g5Parked?: Set<string>;
  layersChanged?: boolean;
  away?: { read: boolean } | null;
  rim?: Rim | null;
  pastSeats?: { from?: Layout['seats']; seats?: Layout['seats']; rim?: Rim | null };
  donneesNeuves?: boolean;
  g5T?: ReturnType<typeof setTimeout>;
  decayT?: ReturnType<typeof setTimeout>;
  dragging?: boolean;
  framed?: boolean;
  userMoved?: boolean;
  elevationDue?: boolean;
  deferReset?: boolean;
  rawOv?: NetworkOverview | null;
  reorder?: boolean;
};

const graph = sharedGraph as SceneGraph;

function onTheGround<T extends { threads: Map<string, { y: number }>; humans: Map<string, { y: number }> }>(layout: T) {
  const { threads, humans } = layout;
  for (const [id, p] of threads) Object.assign(p, standOf(id) || { y: THREAD_LIFT });
  const meId = theHuman()?.id;
  for (const [id, p] of humans) Object.assign(p, id === meId ? { x: 0, y: CIRCUIT_HUMAN, z: 0 } : { y: CIRCUIT_HUMAN });
  return layout;
}

function circuitTower(s: NonNullable<GNode['sess']>) {
  if (replayCut() !== null && s.__then) return circuitHeight(s.__then.tokens, false, s.metrics?.nature);
  const cm = liveContextMetrics(s);
  return circuitHeight(cm?.context_used, isHibernatedSession(s) || s.state === 'hibernated', cm?.nature);
}

const widthOf = (threads: number) => circuitRadius(threads) / G5.columnRadius;

export function liftSessions() {
  const tallest = tallestHeight([...graph.aviz.values()].flatMap(({ n }) => n.sess ? circuitTower(n.sess) : []));
  stepHeights(graph.aviz.values(), (s) => circuitTower(s) / tallest * 100, { ...G5, maxHeight: tallest, base: 0 });
}


function entryOf(n: { id: string; sess: SceneSession }) {
  const s = n.sess;
  return { id: n.id, started: Date.parse(s.started_at) || null, chain: s.chain || null, repo: repoG5(n),
    code: s.code, handoffCodes: s.handoff_codes || null, launcher: s.live_launcher_code || s.launcher_code || null,
    number: s.session_id, formerNumbers: s.handoff_session_ids || null,
    launcherNumber: (s.live_launcher_code ? s.live_launcher_session_id : s.launcher_session_id) || null,
    isMine: s.is_mine !== false, liaisonTeams: (s.liaisons || []).map((t: { id: number }) => t.id) };
}

// Replay reads pastSeats so ended sessions keep their seat during scrub.
function pastSeats() {
  const past = graph.pastSeats;
  return past?.seats && past.from === graph.seats ? past : graph;
}

export function forgetLayout() {
  forgetTidy();
  graph.g5Memory = null;
  graph.seats = graph.pastSeats = graph.rim = undefined;
}

const SUCCESSION_MS = 10 * 60_000;
const leftForGood = (s: SceneSession) => s.state === 'ended' && !isHibernatedSession(s)
  && Date.now() - (Date.parse(s.ended_at || '') || 0) > SUCCESSION_MS;

function unseenSessions(drawn: Set<string>) {
  const out: Map<string, SceneEntry['sessions'][number]> = new Map();
  for (const sess of periodSessions(graph.rawOv?.window)) {
    const node = { id: sessKey(sess), sess };
    if (drawn.has(node.id) || out.has(node.id) || leftForGood(sess)) continue;
    out.set(node.id, entryOf(node));
  }
  return [...out.values()];
}

const BUSY = 0.48;

function drawGround(
  sessions: SceneEntry['sessions'],
  now: Layout,
  later: () => Layout,
  threadsOf: Map<string, number>,
  untangle: boolean,
) {
  const end = later();
  askBoard(sessions.flatMap((s) => {
    const at = end.sessions.get(s.id);
    return at ? [{ id: s.id, repo: s.repo, x: at.x, z: at.z, r: footOf(widthOf(threadsOf.get(s.id) || 0)) }] : [];
  }), end.islands, untangle);
}

function humanThreads(h: Telling, invite: boolean, teammate: boolean) {
  const humThreads: string[] = [];
  if (invite) {
    if (h.thread_id != null) humThreads.push('t:' + h.thread_id);
    for (const p of h.threads || []) {
      if (p && p.thread_id != null) humThreads.push('t:' + p.thread_id);
    }
  } else if (teammate) {
    for (const id of h.teamThreadIds || []) {
      if (id != null) humThreads.push('t:' + id);
    }
    for (const p of h.threads || []) {
      if (p && p.thread_id != null) humThreads.push('t:' + p.thread_id);
    }
  }
  return [...new Set(humThreads)];
}

function cameBack() {
  if (!graph.away?.read) return false;
  graph.away = null;
  cancelTidy();
  graph.reorder = false;
  if (!planSearchPending()) graph.g5Memory = null;
  return true;
}

type G5Seat = ReturnType<Layout['sessions']['get']>;

function noteState(n: GNode, p: { x: number; y: number; z: number }, seat: G5Seat, spoken: Map<string, number>) {
  n.__g5 = { x: p.x, y: p.y, z: p.z };
  n.__rank = seat?.rank;
  n.__width = widthOf(spoken.get(n.id) || 0);
  n.__head = !!seat?.head;
  n.__busy = !!seat && (!n.sess ? seat.h >= G5.base + CIRCUIT_HEIGHT * BUSY
    : circuitWorkShare(n.sess.work_half_hours, Date.now()) >= BUSY * 100);
}

// #2566: while the worker searches, a node without a place yet parks at NaN:
// no finite position draws nothing, so it stays invisible until the layout lands.
function holdPlaces(d: Layout, nodes: GNode[], spoken: Map<string, number>) {
  const parked = graph.g5Parked ?? (graph.g5Parked = new Set<string>());
  parked.clear();
  for (const n of nodes) {
    const p = d.sessions.get(n.id) || d.threads.get(n.id) || d.humans.get(n.id);
    if (p) {
      noteState(n, p, d.sessions.get(n.id), spoken);
      if (!Number.isFinite(n.fx) || !Number.isFinite(n.fy) || !Number.isFinite(n.fz)) {
        n.x = n.fx = p.x; n.y = n.fy = p.y; n.z = n.fz = p.z;
        n.vx = n.vy = n.vz = 0;
      }
    } else {
      n.x = n.y = n.z = NaN;
      n.vx = n.vy = n.vz = 0;
      delete n.fx; delete n.fy; delete n.fz;
      parked.add(n.id);
    }
  }
}

function placeNodes(d: Layout, nodes: GNode[], spoken: Map<string, number>, back: boolean) {
  let placed = 0;
  const underWay: number[] = [];
  for (const n of nodes) {
    const p = d.sessions.get(n.id) || d.threads.get(n.id) || d.humans.get(n.id);
    if (!p) continue;
    noteState(n, p, d.sessions.get(n.id), spoken);
    if (back || !Number.isFinite(n.fx) || !Number.isFinite(n.fy) || !Number.isFinite(n.fz)) {
      n.x = n.fx = p.x; n.y = n.fy = p.y; n.z = n.fz = p.z;
      n.vx = n.vy = n.vz = 0;
      placed += 1;
      if (graph.g5Parked?.delete(n.id)) {
        const v = graph.aviz.get(n.id) || graph.tviz.get(n.id) || graph.hviz.get(n.id);
        if (v) (v as { ne?: number | null }).ne = null;
      }
    } else underWay.push(Math.hypot((n.fx ?? 0) - p.x, (n.fz ?? 0) - p.z));
  }
  return { placed, underWay: travelsOf(underWay) };
}

function settled(d: Layout, again: () => Layout) {
  const seats = d.seats || new Map();
  graph.seats = seats;
  return settleTidy(seats) ? again() : d;
}

function seatedIds(
  thread: Pick<UiOverviewThread, 'sessions' | 'members' | 'member_session_ids'>,
  idOf: (code: string, number?: number) => string | null,
) {
  return [...(thread.sessions || []).map((p) => idOf(p.code, p.session_id)),
    ...(thread.members || []).map((code, rank) => idOf(code, thread.member_session_ids?.[rank]))];
}

export function setG5() {
  const G = graph.G;
  if (!G) return;
  const t0 = redrawNowMs();
  const back = cameBack();
  const { nodes } = G.graphData();
  const idOf = (code: string, number?: number | null) => graph.find?.(number, code)?.node.id ?? null;
  const written: Set<number> = new Set();
  for (const x of graph.humans || []) for (const p of x.threads || []) {
    if (p.thread_id != null) written.add(p.thread_id);
  }
  const entry = { sessions: [], threads: [], humans: [] } as SceneEntry;
  const tallest = tallestHeight(nodes.flatMap(({ sess }) => sess ? circuitTower(sess) : []));
  graph.circuitTallest = tallest;
  const b2Model = graph.b2Model || null;
  if (b2Model) {
    // Hidden layers shrink the sharing model so the scene tightens.
    const layers = activeLayers(graph.dernierOv);
    entry.sharing = { ...b2Model,
      teams: !layers || layers.teams ? b2Model.teams : [],
      organization: !layers || layers.organization ? b2Model.organization : null };
  }
  for (const n of nodes) {
    if (n.fil) {
      n.__humanWrote = written.has(n.fil.id);
      const members = seatedIds(n.fil, idOf);
      const human = n.__humanWrote || !!((n.fil.humans || []).length || (n.fil.human_members || []).length);
      const sh = n.fil.sharing || n.fil.partage;
      const teamId = n.fil.team_id ?? (sh && sh.team && sh.team.id) ?? null;
      entry.threads.push({
        id: n.id,
        msgs: n.fil.messages || 0,
        members: members.filter(Boolean) as string[],
        human,
        shared: Boolean(sh || teamId != null),
        teamId,
      });
    } else if (n.humain) {
      entry.humans.push({
        id: n.id,
        invite: Boolean(n.invite),
        teammate: Boolean(n.teammate),
        peerName: n.peerName || n.humain.display_name || n.humain.name || null,
        threads: humanThreads(n.humain, Boolean(n.invite), Boolean(n.teammate)),
      });
    }
    else if (n.sess) {
      const s = n.sess;
      const past = replayCut() !== null ? s.__then : null;
      if (past?.works) n.__absent = false;
      entry.sessions.push({
        ...entryOf({ id: n.id, sess: s }), working: past ? past.works : sessionWorks(s),
      pct: circuitTower(s) / tallest * 100,
        ownerName: s.owner_display_name || null,
      });
    }
  }
  entry.unseen = unseenSessions(new Set(entry.sessions.map((s) => s.id)));
  const inReplay = replayCut() !== null;
  const memory = inReplay ? null : graph.g5Memory;
  const now = Date.now(), glideMs = REDUCED ? 0 : GLIDE.ms, nets = threadNets();
  const spoken = writtenCounts(nodes.flatMap(({ fil }) => fil || []), idOf);
  const common = { elevation: G5_CAMERA.elevation, glideMs, replay: inReplay, nets, maxHeight: tallest, base: 0 } as Partial<Settings>;
  const lay = (from: Settings['memory'], at: number | undefined, tighten = false, on: Pick<Settings, 'seats' | 'rim'> = inReplay ? pastSeats() : graph) => {
    const { seats, rim } = on;
    return holdLayout(entry, { ...common, seats }, inReplay)
      || onTheGround(layoutG5(entry, { ...common, memory: from, now: at, tighten, seats, rim }));
  };
  if (planStatus(entry, { ...common, seats: graph.seats }, inReplay) === 'defer') {
    if (graph.g5) holdPlaces(graph.g5, nodes, spoken);
    else {
      if (graph.host) graph.host.style.visibility = 'hidden';
      if (graph.labelLayer) graph.labelLayer.style.visibility = 'hidden';
    }
    return;
  }
  if (!inReplay) noteTidy(entry.sessions, nets, entry.sharing, (seats, rim) => lay(null, now, false, { seats, rim: rim ?? graph.rim }));
  let d = lay(memory, inReplay ? undefined : now, !!graph.layersChanged);
  if (!inReplay && back) d = settled(d, () => lay(null, now));
  if (!inReplay) graph.g5Memory = d.memory;
  // Replay writes pastSeats so returning to live restores original seats.
  if (!inReplay) Object.assign(graph, { seats: d.seats, rim: d.rim });
  else graph.pastSeats = { from: graph.seats, seats: d.seats, rim: d.rim };
  scheduleGlide(d.gliding);
  graph.layersChanged = false;
  if (graph.deferReset) {
    graph.deferReset = false;
    for (const n of nodes) { delete n.fx; delete n.fy; delete n.fz; }
  }
  const { placed, underWay } = placeNodes(d, nodes, spoken, back);
  const { moved, maxTravel } = memory ? newlyMoved(memory, d.memory) : underWay;
  graph.g5 = d;
  if (graph.host) graph.host.style.visibility = '';
  if (graph.labelLayer) graph.labelLayer.style.visibility = '';
  graph.g5End = () => (d.gliding ? lay(d.memory, now + GLIDE.ms) : d);
  updateIslands();
  holdTidy();
  drawGround(entry.sessions, d, graph.g5End, spoken, back);
  if (placed + moved > 0) {
    recordNetworkRedraw({
      step: 'layout_recompute',
      cause: activeRedrawCause(back ? 'tab_return' : 'live_overview'),
      view: 'circuit',
      moved,
      placed,
      maxTravel,
      nodes: nodes.length,
      durationMs: redrawNowMs() - t0,
    });
  }
  // Fresh data already reheats the engine; otherwise delay so 3D library finishes simulation setup.
  if (placed + underWay.moved > 0 && !graph.donneesNeuves) {
    clearTimeout(graph.g5T);
    graph.g5T = setTimeout(() => { if (graph.G) graph.G.d3ReheatSimulation(); }, 30);
  }
  graph.donneesNeuves = false;
  if (inReplay) graph.reorder = false;
  if (graph.reorder && planStatus(entry, common, false) !== 'defer') reorderTo(lay(null, now, false, {}));
}

function reorderTo(end: Layout) {
  graph.reorder = false;
  reorder(end, (ms) => withoutCameraReframeTelemetry(() => frameOn(end, ms, true)));
}

export function reorderScene() {
  if (rendered().partition || replayCut() !== null || graph.away || !graph.g5 || planSearchPending()) {
    withoutCameraReframeTelemetry(() => frameView(true));
    return;
  }
  graph.reorder = true;
  setG5();
}

export function frameLayout(ms: number) {
  graph.elevationDue = true;
  graph.userMoved = false;
  if (graph.g5) frameOn(graph.g5End ? graph.g5End() : graph.g5, ms);
}

function scheduleGlide(gliding: boolean) {
  clearTimeout(graph.decayT);
  if (!gliding) return;
  graph.decayT = setTimeout(() => {
    if (!graph.G || current !== 'reseau') return;
    if (graph.dragging) { scheduleGlide(gliding); return; }
    withRedrawCause('tidy_timer', () => setG5());
  }, GLIDE_STEP_MS);
}

function frameOn(d: Layout, ms?: number, force = false) {
  const was = graph.g5;
  const places: Array<[SceneNodeType, number | undefined, number | undefined, number | undefined, { x: number; y: number; z: number } | undefined]> = [];
  for (const n of graph.nodes.values()) {
    const p = d.sessions.get(n.id) || d.threads.get(n.id) || d.humans.get(n.id);
    if (!p) continue;
    places.push([n, n.x, n.y, n.z, n.__g5]);
    n.x = p.x; n.y = p.y; n.z = p.z; n.__g5 = { x: p.x, y: p.y, z: p.z };
  }
  graph.g5 = d;
  frameView(force, ms);
  graph.g5 = was;
  for (const [n, x, y, z, g5] of places) { n.x = x; n.y = y; n.z = z; n.__g5 = g5; }
}

// Snap residual glide offsets when the simulation stops at low frame rates.
export function finishG5() {
  if (!graph.G) return false;
  let remainder = false;
  for (const n of graph.nodes.values()) {
    const c = n.__g5;
    if (!c || !Number.isFinite(n.fx)) continue;
    // In Circuit, liveCircuit() animates n.fy continuously; ignore y so stop does not reheat in a 4s loop.
    if (Math.abs((n.fx as number) - c.x) + Math.abs((n.fz ?? 0) - c.z) > 0.05) {
      n.fx = c.x;
      n.fz = c.z;
      remainder = true;
    }
  }
  if (remainder) graph.G.d3ReheatSimulation();
  return remainder;
}

export interface ColumnView {
  colonne?: { visible: boolean; position: { y: number }; scale: { set: (x: number, y: number, z: number) => void } } | null;
  aretes?: { visible: boolean; position: { y: number }; scale: { set: (x: number, y: number, z: number) => void } } | null;
  socle?: { visible: boolean; position: { y: number } } | null;
  colArmature?: { base: { visible: boolean; position: { y: number } }; cap: { visible: boolean; position: { y: number } } } | null;
  unite?: { poser: (y: number, head: number, hc: number, now: number, worked: boolean) => void } | null;
  n: SceneNode & { __rank?: number; __width?: number };
  travaille?: boolean;
}

export function setColumn(v: ColumnView) {
  if (!v.colonne || !v.aretes) return;
  v.colonne.visible = true; v.aretes.visible = (!v.unite || !!DA.gardeFut);
  if (v.socle) v.socle.visible = true;
  if (v.colArmature) { v.colArmature.base.visible = true; v.colArmature.cap.visible = true; }
  const head = columnHead(0).ts * 0.42;
  const hc = Math.max(0.5, (Number.isFinite(v.n.y) ? (v.n.y as number) : 0) - head);
  const w = v.n.__width || widthOf(0);
  v.colonne.position.y = -head; v.colonne.scale.set(w, hc, w);
  v.aretes.position.y = -head; v.aretes.scale.set(w, hc, w);
  if (v.socle) { v.socle.position.y = 0.3 - (Number.isFinite(v.n.y) ? (v.n.y as number) : 0); }
  if (v.colArmature) {
    v.colArmature.base.position.y = 0.55 - (Number.isFinite(v.n.y) ? (v.n.y as number) : 0);
    v.colArmature.cap.position.y = -head;
  }
  if (v.unite) {
    const R = graph.g5 && graph.g5.rule;
    v.unite.poser(Number.isFinite(v.n.y) ? (v.n.y as number) : 0, head, R ? R.base + R.hmax : hc, performance.now(), !!v.travaille && !REDUCED);
  }
}
