
import { DA } from './network-style.js';
import { THREAD_LIFT } from './network-city-threads-pure.js';
import { footOf } from './network-city-bases-pure.js';
import { sunHeight, theHuman } from './network-city-rings.js';
import { askBoard, standOf, threadNets } from './network-city-threads.js';
import { CIRCUIT_HUMAN } from './network-circuit-tracks-pure.js';
import { stepHeights } from './network-step-pure.js';
import { G5_CAMERA, GLIDE_STEP_MS, repoG5 } from './network-g5-facts.js';
import { CITY_HEIGHT, cityContextShare, citySleepShare, cityWidth, cityWorkShare, writtenCounts } from './network-city-places-pure.js';
import { circuitHeight, circuitRadius, tallestHeight } from './network-circuit-size-pure.js';
import { isHibernatedSession, liveContextMetrics } from '../sessions/warm-hibernate-pure.ts';
import { G5, GLIDE, columnHead, layoutG5 } from './network-g5-pure.js';
import { REDUCED } from './network-palette.js';
import { replayCut } from './network-timeline.js';
import { activeLayers } from './network-links.ts';
import { nodeVisibleUnderLayers } from '../threads/share-pure.ts';
import { current } from '../shell/state.ts';
import { cancelTidy, forgetTidy, holdTidy, noteAim, noteTidy, settleTidy } from './network-circuit-tidy.js';
import { frameView } from './network-frame.ts';
import { graph as sharedGraph } from './network-graph.ts';
import { rendered } from './network-renders.js';
import { periodSessions } from './network-view-state.js';
import { sessKey } from './network-facts.js';
import { sessionWorks } from './network-session-state.js';
import { updateIslands } from './network-islands.ts';

/**
 * @typedef {import('./network-g5-measures-pure.js').Settings} Settings
 * @typedef {import('./network-g5-measures-pure.js').Sharing} Sharing
 * @typedef {import('./network-g5-measures-pure.js').EntrySession} EntrySession
 * @typedef {import('./network-g5-measures-pure.js').EntryThread} EntryThread
 * @typedef {import('./network-g5-measures-pure.js').EntryHuman} EntryHuman
 * @typedef {import('./network-facts.js').SceneSession} SceneSession
 * @typedef {import('./network-update-nodes.js').Telling} Telling
 * @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThread} UiThread
 * @typedef {UiThread & {partage?: UiThread['sharing']}} G5Thread
 * @typedef {object} GNode
 * @property {string} id
 * @property {number} x @property {number} y @property {number} z
 * @property {number} [vx] @property {number} [vy] @property {number} [vz]
 * @property {number|null} [fx] @property {number|null} [fy] @property {number|null} [fz]
 * @property {G5Thread|null|undefined} [fil]
 * @property {Telling|null|undefined} [humain]
 * @property {(SceneSession & {__then?: {works: boolean, pct?: number|null, context?: number|null,
 *   tokens?: number|null, unborn?: boolean}})|null} [sess]
 * @property {boolean} [invite] @property {boolean} [teammate]
 * @property {string} [peerName]
 * @property {boolean} [__humanWrote] @property {boolean} [__absent] @property {boolean} [__head] @property {boolean} [__busy]
 * @property {number} [__rank] @property {number} [__width]
 * @property {{x: number, y: number, z: number}} [__g5]
 * @typedef {{sessions: Array<EntrySession & {repo: string}>, threads: EntryThread[], humans: EntryHuman[],
 *   sharing?: Sharing|null, unseen?: EntrySession[]}} SceneEntry
 * @typedef {ReturnType<typeof layoutG5>} Layout
 * @typedef {{graphData: () => {nodes: GNode[]}, d3ReheatSimulation: () => void}} ForceGraph
 * @typedef {Omit<typeof sharedGraph, 'G'> & {G: ForceGraph|null,
 *   humans?: Array<{threads?: Array<{thread_id?: number|null}>}>, b2Model?: Sharing|null,
 *   circuitTallest?: number, g5Memory?: Layout['memory']|null, seats?: Partial<Record<'city'|'circuit', Layout['seats']>>, g5?: Layout, g5End?: () => Layout, layersChanged?: boolean, away?: {read: boolean}|null,
 *   pastSeats?: {from?: Layout['seats'], city?: Layout['seats'], circuit?: Layout['seats']},
 *   donneesNeuves?: boolean, g5T?: ReturnType<typeof setTimeout>, decayT?: ReturnType<typeof setTimeout>,
 *   dragging?: boolean, framed?: boolean, userMoved?: boolean, elevationDue?: boolean,
 *   rawOv?: import('./network-view-state.js').NetworkOverview|null}} SceneGraph
 */

const graph = /** @type {SceneGraph} */ (sharedGraph);

/**
 * @template {{threads: Map<string, {y: number}>, humans: Map<string, {y: number}>}} T
 * @param {T} layout
 */
function onTheGround(layout) {
  const { threads, humans } = layout, round = !!rendered().circuit;
  for (const [id, p] of threads) Object.assign(p, standOf(id) || { y: THREAD_LIFT });
  const meId = theHuman()?.id;
  if (round) {
    for (const [id, p] of humans) Object.assign(p, id === meId ? { x: 0, y: CIRCUIT_HUMAN, z: 0 } : { y: CIRCUIT_HUMAN });
  } else {
    const sun = humans.get(meId);
    if (sun) Object.assign(sun, { y: sunHeight() });
  }
  return layout;
}

const cityMeasures = (/** @type {number} */ tallest) => rendered().circuit ? { maxHeight: tallest, base: 0 }
  : { maxHeight: CITY_HEIGHT };

function circuitTower(/** @type {NonNullable<GNode['sess']>} */ s) {
  if (replayCut() !== null && s.__then) return circuitHeight(s.__then.tokens, false);
  return circuitHeight(liveContextMetrics(s)?.context_used, isHibernatedSession(s) || s.state === 'hibernated');
}

const widthOf = (/** @type {number} */ threads) => rendered().circuit ? circuitRadius(threads) / G5.columnRadius : cityWidth(threads);

export function liftSessions() {
  const round = !!rendered().circuit;
  const tallest = round ? tallestHeight([...graph.aviz.values()].flatMap(({ n }) => n.sess ? circuitTower(n.sess) : [])) : 0;
  stepHeights(graph.aviz.values(), (s) => (round ? circuitTower(s) / tallest * 100 : s.__then?.context ?? s.__then?.pct ?? 0),
    { ...G5, ...cityMeasures(tallest) });
}

function towerShare(/** @type {SceneSession} */ s) {
  if (isHibernatedSession(s) || s.state === 'hibernated') return citySleepShare(s.handoff_note_chars);
  return cityContextShare(liveContextMetrics(s)?.context_used);
}

function entryOf(/** @type {{id: string, sess: SceneSession}} */ n) {
  const s = n.sess;
  return { id: n.id, started: Date.parse(s.started_at) || null, chain: s.chain || null, repo: repoG5(n),
    code: s.code, handoffCodes: s.handoff_codes || null, launcher: s.live_launcher_code || s.launcher_code || null,
    isMine: s.is_mine !== false, liaisonTeams: (s.liaisons || []).map((/** @type {{id: number}} */ t) => t.id) };
}

// Replay reads pastSeats so ended sessions keep their seat during scrub.
function pastSeats(/** @type {'city'|'circuit'} */ view) {
  const past = graph.pastSeats;
  return past?.[view] && past.from === graph.seats?.[view] ? past : graph.seats;
}

export function forgetLayout() {
  forgetTidy();
  graph.g5Memory = null;
  graph.seats = graph.pastSeats = undefined;
}

/**
 * Include unseen period sessions so every view assigns identical repository seats.
 * @param {Set<string>} drawn
 */
function unseenSessions(drawn) {
  const ov = graph.rawOv;
  const layers = activeLayers(ov);
  /** @type {Map<string, SceneEntry['sessions'][number]>} */ const out = new Map();
  for (const sess of periodSessions(ov?.window)) {
    const node = { id: sessKey(sess), sess };
    if (drawn.has(node.id) || out.has(node.id) || (layers && !nodeVisibleUnderLayers(node, layers))) continue;
    out.set(node.id, entryOf(node));
  }
  return [...out.values()];
}

const BUSY = 0.48;

function drawGround(/** @type {SceneEntry['sessions']} */ sessions, /** @type {Layout} */ now, /** @type {() => Layout} */ later,
  /** @type {Map<string, number>} */ threadsOf) {
  const end = later();
  askBoard(sessions.flatMap((s) => {
    const at = end.sessions.get(s.id);
    return at ? [{ id: s.id, repo: s.repo, x: at.x, z: at.z, r: footOf(widthOf(threadsOf.get(s.id) || 0)) }] : [];
  }), end.islands);
}

/**
 * @param {Telling} h
 * @param {boolean} invite
 * @param {boolean} teammate
 */
function humanThreads(h, invite, teammate) {
  /** @type {string[]} */ const humThreads = [];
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
  graph.g5Memory = null;
  return true;
}

/** @param {Layout} d @param {() => Layout} again */
function settled(d, again) {
  const seats = d.seats || new Map();
  graph.seats = { ...graph.seats, circuit: seats };
  if (!settleTidy(seats)) return d;
  const made = again();
  noteAim(made.seats || new Map());
  return made;
}

export function setG5() {
  const G = graph.G;
  if (!G) return;
  const back = cameBack();
  const { nodes } = G.graphData();
  const idOf = (/** @type {string} */ code) => { const e = graph.byCode && graph.byCode.get(code); return e ? e.node.id : null; };
  /** @type {Set<number>} */
  const written = new Set();
  for (const x of graph.humans || []) for (const p of x.threads || []) {
    if (p.thread_id != null) written.add(p.thread_id);
  }
  const entry = /** @type {SceneEntry} */ ({ sessions: [], threads: [], humans: [] });
  const round = !!rendered().circuit;
  const tallest = round ? tallestHeight(nodes.flatMap(({ sess }) => sess ? circuitTower(sess) : [])) : 0;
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
      const members = [...(n.fil.sessions || []).map((/** @type {{code: string}} */ p) => idOf(p.code)), ...(n.fil.members || []).map(idOf)];
      const human = n.__humanWrote || !!((n.fil.humans || []).length || (n.fil.human_members || []).length);
      const sh = n.fil.sharing || n.fil.partage;
      const teamId = n.fil.team_id ?? (sh && sh.team && sh.team.id) ?? null;
      entry.threads.push({
        id: n.id,
        msgs: n.fil.messages || 0,
        members: /** @type {string[]} */ (members.filter(Boolean)),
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
      pct: round ? circuitTower(s) / tallest * 100 : past ? past.context ?? past.pct : towerShare(s),
        ownerName: s.owner_display_name || null,
      });
    }
  }
  entry.unseen = unseenSessions(new Set(entry.sessions.map((s) => s.id)));
  const inReplay = replayCut() !== null, view = rendered().circuit ? 'circuit' : 'city';
  const memory = inReplay ? null : graph.g5Memory;
  const now = Date.now(), glideMs = REDUCED ? 0 : GLIDE.ms, { nets } = threadNets();
  const lay = (/** @type {Settings['memory']} */ from, /** @type {number|undefined} */ at, tighten = false, /** @type {Settings['seats']} */ on = undefined) => onTheGround(layoutG5(entry, { elevation: G5_CAMERA.elevation, memory: from, now: at, glideMs, tighten, city: true, plan: true, circuit: !!rendered().circuit, replay: inReplay, seats: on || (inReplay ? pastSeats(view) : graph.seats)?.[view], nets, ...cityMeasures(tallest) }));
  if (round && !inReplay) noteTidy(entry.sessions, nets, entry.sharing, (on) => lay(null, now, false, on));
  let d = lay(memory, inReplay ? undefined : now, !!graph.layersChanged);
  if (round && !inReplay) {
    noteAim(d.seats || new Map());
    if (back) d = settled(d, () => lay(null, now));
  }
  if (!inReplay) graph.g5Memory = d.memory;
  // Replay writes pastSeats so returning to live restores original seats.
  if (!inReplay) graph.seats = { ...graph.seats, [view]: d.seats };
  else graph.pastSeats = { from: graph.seats?.[view], [view]: d.seats };
  scheduleGlide(d.gliding);
  graph.layersChanged = false;
  let moves = false;
  const spoken = writtenCounts(nodes.flatMap(({ fil }) => fil || []), idOf);
  for (const n of nodes) {
    const p = d.sessions.get(n.id) || d.threads.get(n.id) || d.humans.get(n.id);
    if (!p) continue;
    n.__g5 = { x: p.x, y: p.y, z: p.z };
    const seat = d.sessions.get(n.id);
    n.__rank = seat?.rank;
    n.__width = widthOf(spoken.get(n.id) || 0);
    n.__head = !!seat?.head;
    n.__busy = !!seat && (!n.sess ? seat.h >= G5.base + CITY_HEIGHT * BUSY
      : cityWorkShare(n.sess.work_half_hours, Date.now()) >= BUSY * 100);
    if (back || !Number.isFinite(n.fx) || !Number.isFinite(n.fy) || !Number.isFinite(n.fz)) {
      n.x = n.fx = p.x; n.y = n.fy = p.y; n.z = n.fz = p.z;
      n.vx = n.vy = n.vz = 0;
      moves = true;
    } else if (Math.abs((n.fx ?? 0) - p.x) + (round ? 0 : Math.abs((n.fy ?? 0) - p.y)) + Math.abs((n.fz ?? 0) - p.z) > 0.05) moves = true;
  }
  graph.g5 = d;
  graph.g5End = () => (d.gliding ? lay(d.memory, now + GLIDE.ms) : d);
  updateIslands();
  holdTidy();
  drawGround(entry.sessions, d, graph.g5End, spoken);
  // Fresh data already reheats the engine; otherwise delay so 3D library finishes simulation setup.
  if (moves && !graph.donneesNeuves) {
    clearTimeout(graph.g5T);
    graph.g5T = setTimeout(() => { if (graph.G) graph.G.d3ReheatSimulation(); }, 30);
  }
  graph.donneesNeuves = false;
}

// Reset elevation and manual-orbit state on explicit reframe.
export function frameLayout(/** @type {number} */ ms) {
  graph.elevationDue = true;
  graph.userMoved = false;
  if (graph.g5) frameOn(graph.g5End ? graph.g5End() : graph.g5, ms);
}

/**
 * @param {boolean} gliding
 */
function scheduleGlide(gliding) {
  clearTimeout(graph.decayT);
  if (!gliding) return;
  graph.decayT = setTimeout(() => {
    if (!graph.G || current !== 'reseau') return;
    if (graph.dragging) { scheduleGlide(gliding); return; }
    setG5();
  }, GLIDE_STEP_MS);
}

/**
 * @param {Layout} d @param {number} ms
 */
function frameOn(d, ms) {
  const was = graph.g5;
  /** @type {Array<[import('../../../tests/front/types/network-scene.js').SceneNode, number | undefined, number | undefined, number | undefined, { x: number, y: number, z: number } | undefined]>} */
  const places = [];
  for (const n of graph.nodes.values()) {
    const p = d.sessions.get(n.id) || d.threads.get(n.id) || d.humans.get(n.id);
    if (!p) continue;
    places.push([n, n.x, n.y, n.z, n.__g5]);
    n.x = p.x; n.y = p.y; n.z = p.z; n.__g5 = { x: p.x, y: p.y, z: p.z };
  }
  graph.g5 = d;
  frameView(false, ms);
  graph.g5 = was;
  for (const [n, x, y, z, g5] of places) { n.x = x; n.y = y; n.z = z; n.__g5 = g5; }
}

// Snap residual glide offsets when the simulation stops at low frame rates.
export function finishG5() {
  if (!graph.G) return false;
  const circuit = !!rendered().circuit;
  let remainder = false;
  for (const n of graph.nodes.values()) {
    const c = n.__g5;
    if (!c || !Number.isFinite(n.fx)) continue;
    // In Circuit, liveCircuit() animates n.fy continuously; ignore y so stop does not reheat in a 4s loop.
    const dy = circuit ? 0 : Math.abs((n.fy ?? 0) - c.y);
    if (Math.abs(/** @type {number} */ (n.fx) - c.x) + dy + Math.abs((n.fz ?? 0) - c.z) > 0.05) {
      n.fx = c.x;
      if (!circuit) n.fy = c.y;
      n.fz = c.z;
      remainder = true;
    }
  }
  if (remainder) graph.G.d3ReheatSimulation();
  return remainder;
}

/**
 * @typedef {object} ColumnView
 * @property {{visible: boolean, position: {y: number}, scale: {set: (x: number, y: number, z: number) => void}} | null} [colonne]
 * @property {{visible: boolean, position: {y: number}, scale: {set: (x: number, y: number, z: number) => void}} | null} [aretes]
 * @property {{visible: boolean, position: {y: number}} | null} [socle]
 * @property {{base: {visible: boolean, position: {y: number}}, cap: {visible: boolean, position: {y: number}}} | null} [colArmature]
 * @property {{poser: (y: number, head: number, hc: number, now: number, worked: boolean) => void} | null} [unite]
 * @property {import('./network-facts.js').SceneNode & {__rank?: number, __width?: number}} n
 * @property {boolean} [travaille]
 */

/**
 * @param {ColumnView} v
 */
export function setColumn(v) {
  if (!v.colonne || !v.aretes) return;
  v.colonne.visible = true; v.aretes.visible = (!v.unite || !!DA.gardeFut);
  if (v.socle) v.socle.visible = true;
  if (v.colArmature) { v.colArmature.base.visible = true; v.colArmature.cap.visible = true; }
  const head = columnHead(0).ts * 0.42;
  const hc = Math.max(0.5, (Number.isFinite(v.n.y) ? /** @type {number} */ (v.n.y) : 0) - head);
  const w = v.n.__width || cityWidth(0);
  v.colonne.position.y = -head; v.colonne.scale.set(w, hc, w);
  v.aretes.position.y = -head; v.aretes.scale.set(w, hc, w);
  if (v.socle) { v.socle.position.y = 0.3 - (Number.isFinite(v.n.y) ? /** @type {number} */ (v.n.y) : 0); }
  if (v.colArmature) {
    v.colArmature.base.position.y = 0.55 - (Number.isFinite(v.n.y) ? /** @type {number} */ (v.n.y) : 0);
    v.colArmature.cap.position.y = -head;
  }
  if (v.unite) {
    const R = graph.g5 && graph.g5.rule;
    v.unite.poser(Number.isFinite(v.n.y) ? /** @type {number} */ (v.n.y) : 0, head, R ? R.base + R.hmax : hc, performance.now(), !!v.travaille && !REDUCED);
  }
}
