/*
 * Odea v2 — the user's interface, network-g5.js:
 * the "Islands" (G5) layout applied to the Network scene: computes the places of the nodes,
 * pins them, glides them softly to their new place, frames the camera on the crown and sets
 * the height of a session column. Owner of the glide (`graph.glisse`, `graph.g5Memory`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { DA } from './network-style.js';
import { THREAD_LIFT } from './network-city-threads-pure.js';
import { footOf } from './network-city-bases-pure.js';
import { SUN_HEIGHT, theHuman } from './network-city-rings.js';
import { askBoard, standOf, threadNets } from './network-city-threads.js';
import { stepHeights } from './network-step-pure.js';
import { FOREST_HEIGHT } from './network-forest-pure.js';
import { stemEnd } from './network-forest.js';
import { G5_CAMERA, GLIDE_STEP_MS, repoG5 } from './network-g5-facts.js';
import { CITY_HEIGHT, CITY_WIDTHS, cityContextShare, citySleepShare, cityWidth, cityWorkShare, writtenCounts } from './network-city-places-pure.js';
import { isHibernatedSession, liveContextMetrics } from '../sessions/warm-hibernate-pure.js';
import { G5, GLIDE, columnHead, layoutG5 } from './network-g5-pure.js';
import { REDUCED } from './network-palette.js';
import { replayCut } from './network-timeline.js';
import { activeLayers } from './network-links.js';
import { nodeVisibleUnderLayers } from '../threads/share-pure.js';
import { current } from '../shell/state.js';
import { dressThread } from './network-viz.js';
import { frameView } from './network-frame.js';
import { graph as sharedGraph } from './network-graph.js';
import { rendered } from './network-renders.js';
import { periodSessions } from './network-view-state.js';
import { sessKey } from './network-facts.js';
import { sessionWorks } from './network-session-state.js';
import { updateIslands } from './network-islands.js';

/**
 * @typedef {import('./network-g5-measures-pure.js').Settings} Settings
 * @typedef {import('./network-g5-measures-pure.js').Sharing} Sharing
 * @typedef {import('./network-g5-measures-pure.js').EntrySession} EntrySession
 * @typedef {import('./network-g5-measures-pure.js').EntryThread} EntryThread
 * @typedef {import('./network-g5-measures-pure.js').EntryHuman} EntryHuman
 * @typedef {{sessions: Array<EntrySession & {repo: string}>, fils: EntryThread[], humains: EntryHuman[],
 *   sharing?: Sharing|null, unseen?: EntrySession[]}} SceneEntry
 * @typedef {ReturnType<typeof layoutG5>} Layout
 * @typedef {{graphData: () => {nodes: any[]}, d3ReheatSimulation: () => void}} ForceGraph the part
 * of the 3D library read here; it has no types of its own
 * @typedef {Omit<typeof sharedGraph, 'G'> & {G: ForceGraph|null,
 *   humains?: Array<{threads?: Array<{thread_id?: number|null}>}>, b2Model?: Sharing|null,
 *   g5Memory?: Layout['memoire']|null, seats?: Partial<Record<'city'|'forest', Layout['seats']>>, g5?: Layout, g5End?: () => Layout, layersChanged?: boolean,
 *   pastSeats?: {from?: Layout['seats'], city?: Layout['seats'], forest?: Layout['seats']},
 *   donneesNeuves?: boolean, g5T?: ReturnType<typeof setTimeout>, decayT?: ReturnType<typeof setTimeout>,
 *   dragging?: boolean, framed?: boolean, userMoved?: boolean}} SceneGraph
 */

// the scene state with what the view adds as it goes, which `network-graph.js` does not declare
const graph = /** @type {SceneGraph} */ (sharedGraph);

/**
 * In the city the threads lie on the ground or hang on their golden ring, and the human stands
 * over the tallest tower.
 *
 * @template {{fils: Map<string, {y: number}>, humains: Map<string, {y: number}>}} T
 * @param {T} layout
 */
function onTheGround(layout) {
  const { fils, humains } = layout, city = !rendered().forest;
  for (const [id, p] of fils) Object.assign(p, (city && standOf(id)) || { y: THREAD_LIFT });
  const sun = city && humains.get(theHuman()?.id);
  if (sun) sun.y = SUN_HEIGHT;
  return layout;
}

/** The height of the rendering in use: columns in the city, stems in the forest. */
const cityMeasures = () => ({ hauteurMax: rendered().forest ? FOREST_HEIGHT : CITY_HEIGHT });

/** While the time bar moves: the heights of the slice shown, nothing laid out again. */
export function liftSessions() {
  const forest = !!rendered().forest;
  stepHeights(graph.aviz.values(), (s) => (forest ? stemEnd(s) * 100 : s.__then?.context ?? s.__then?.pct ?? 0),
    { ...G5, ...cityMeasures() });
}

/** The height of a tower, in %: the context of the session, or what a hibernated one left. */
function towerShare(/** @type {any} */ s) {
  if (isHibernatedSession(s) || s.state === 'hibernated') return citySleepShare(s.handoff_note_chars);
  return cityContextShare(liveContextMetrics(s)?.context_used);
}

/** What the layout reads of a session, drawn or not: who it is and where it sits. */
function entryOf(/** @type {any} */ n) {
  const s = n.sess;
  return { id: n.id, started: Date.parse(s.started_at) || null, chain: s.chain || null, repo: repoG5(n),
    code: s.code, launcher: s.live_launcher_code, isMine: s.is_mine !== false,
    liaisonTeams: (s.liaisons || s.liaison || []).map((/** @type {{id: number}} */ t) => t.id) };
}

/**
 * The seats a replay reads: those of now, and those it gave to sessions ended since, so that a
 * session stands at the same place from one instant to the next.
 */
function pastSeats(/** @type {'city'|'forest'} */ view) {
  const past = graph.pastSeats;
  return past?.[view] && past.from === graph.seats?.[view] ? past : graph.seats;
}

/** Forgets the glide memory and the seats: the next layout starts as at a load. */
export function forgetLayout() {
  graph.g5Memory = null;
  graph.seats = graph.pastSeats = undefined;
}

/**
 * The sessions of the period the view does not draw, the city leaving the ended ones: they keep
 * their seat (`periodSessions`).
 * @param {Set<string>} drawn the ids of the sessions the view draws
 */
function unseenSessions(drawn) {
  const ov = /** @type {any} */ (sharedGraph).rawOv;
  const layers = activeLayers(ov);
  /** @type {Map<string, any>} */ const out = new Map();
  for (const sess of periodSessions(ov?.window)) {
    const node = { id: sessKey(sess), sess };
    if (drawn.has(node.id) || out.has(node.id) || (layers && !nodeVisibleUnderLayers(node, layers))) continue;
    out.set(node.id, entryOf(node));
  }
  return [...out.values()];
}

/** The share of the tallest tower from which a working session is named from afar. */
const BUSY = 0.48;

/** The tracks of the threads; the forest has branches instead. */
function drawGround(/** @type {SceneEntry['sessions']} */ sessions, /** @type {Layout} */ now, /** @type {() => Layout} */ later,
  /** @type {Map<string, number>} */ threadsOf) {
  const city = !rendered().forest;
  if (!city) return;
  const end = later();   // the tracks go where the glide ends
  askBoard(sessions.flatMap((s) => {
    const at = end.sessions.get(s.id);
    return at ? [{ id: s.id, repo: s.repo, x: at.x, z: at.z, r: footOf(cityWidth(threadsOf.get(s.id) || 0)) }] : [];
  }), end.iles);
}

/**
 * Computes the G5 layout of the graph nodes and pins each: a new node is placed there right
 * away, an already placed one slides there (force `g5`, the simulation is restarted if a
 * target moved).
 */
export function setG5() {
  const G = graph.G;
  if (!G) return;
  const { nodes } = G.graphData();
  const idOf = (/** @type {string} */ code) => { const e = graph.byCode && graph.byCode.get(code); return e ? e.node.id : null; };
  const written = new Set();
  for (const x of graph.humains || []) for (const p of x.threads || []) written.add(p.thread_id);
  const entry = /** @type {SceneEntry} */ ({ sessions: [], fils: [], humains: [] });
  const b2Model = graph.b2Model || null;
  if (b2Model) {
    // what a layer hides takes no room either: the scene tightens, and the view with it
    const layers = activeLayers(graph.dernierOv);
    entry.sharing = { ...b2Model,
      teams: !layers || layers.teams ? b2Model.teams : [],
      organization: !layers || layers.organization ? b2Model.organization : null };
  }
  for (const n of nodes) {
    if (n.fil) {
      n.__humainEcrit = written.has(n.fil.id);
      const members = [...(n.fil.sessions || []).map((/** @type {{code: string}} */ p) => idOf(p.code)), ...(n.fil.members || []).map(idOf)];
      // the human takes part (writes there or is a member): the thread goes up to the top
      // floor
      const human = n.__humainEcrit || !!((n.fil.humans || []).length || (n.fil.human_members || []).length);
      const sh = n.fil.sharing || n.fil.partage;
      const teamId = n.fil.team_id ?? (sh && sh.team && sh.team.id) ?? null;
      entry.fils.push({
        id: n.id,
        msgs: n.fil.messages || 0,
        membres: members.filter(Boolean),
        humain: human,
        shared: Boolean(sh || teamId != null),
        teamId,
      });
    } else if (n.humain) {
      /** @type {string[]} */ const humThreads = [];
      if (n.invite) {
        if (n.humain.thread_id != null) humThreads.push('t:' + n.humain.thread_id);
        for (const p of n.humain.threads || []) {
          if (p && p.thread_id != null) humThreads.push('t:' + p.thread_id);
        }
      } else if (n.teammate) {
        for (const id of n.humain.teamThreadIds || []) {
          if (id != null) humThreads.push('t:' + id);
        }
        for (const p of n.humain.threads || []) {
          if (p && p.thread_id != null) humThreads.push('t:' + p.thread_id);
        }
      }
      entry.humains.push({
        id: n.id,
        invite: Boolean(n.invite),
        teammate: Boolean(n.teammate),
        peerName: n.peerName || n.humain.display_name || n.humain.name || null,
        // guests sit on a ring in the direction of their threads (beyond the teams when shown);
        // teammates pass their thread links so compass orientation can align human-only peers.
        fils: [...new Set(humThreads)],
      });
    }
    else if (n.sess) {
      const past = replayCut() !== null ? n.sess.__then : null;
      if (past?.works) n.__absent = false;   // at work: never dimmed for having written nothing
      entry.sessions.push({
        ...entryOf(n), travaille: past ? past.works : sessionWorks(n.sess),
        // in the city, a column is as tall as the context of the session, and stands by its launcher
        // in the forest a stem reaches the top, where the instant shown is, or stops where it ended
      pct: rendered().forest ? stemEnd(n.sess) * 100 : past ? past.context ?? past.pct : towerShare(n.sess),
        ownerName: n.sess.owner_display_name || null,
      });
    }
  }
  entry.unseen = unseenSessions(new Set(entry.sessions.map((s) => s.id)));
  const inReplay = replayCut() !== null, view = rendered().forest ? 'forest' : 'city';   // each view has its own places
  const memory = inReplay ? null : graph.g5Memory;
  // the clock drives the glides; a replayed slice is always drawn afresh
  const now = Date.now(), glideMs = REDUCED ? 0 : GLIDE.ms, { nets } = threadNets();
  const lay = (/** @type {Settings['memoire']} */ from, /** @type {number|undefined} */ at, tighten = false) => onTheGround(layoutG5(entry, /** @type {any} */ ({ elevation: G5_CAMERA.elevation, memoire: from, now: at, glideMs, tighten, city: true, plan: !rendered().forest, seats: (inReplay ? pastSeats(view) : graph.seats)?.[view], nets, ...cityMeasures() })));
  const d = lay(memory, inReplay ? undefined : now, !!graph.layersChanged);
  if (!inReplay) graph.g5Memory = d.memoire;
  // kept while the page is open (a new period starts afresh, `applyReset`); a replay writes
  // nothing, so that "now" is found again as it was
  if (!inReplay) graph.seats = { ...graph.seats, [view]: d.seats };
  else graph.pastSeats = { from: graph.seats?.[view], [view]: d.seats };
  scheduleGlide(d.gliding);
  // sessions left, or a layer changed: the view goes, in the same time, where the scene goes.
  // The camera never moves on its own.
  graph.layersChanged = false;
  let moves = false;
  const spoken = writtenCounts(nodes.flatMap(({ fil }) => fil || []), idOf);
  for (const n of nodes) {
    const p = d.sessions.get(n.id) || d.fils.get(n.id) || d.humains.get(n.id);
    if (!p) continue;
    n.__g5 = { x: p.x, y: p.y, z: p.z };
    const seat = d.sessions.get(n.id);
    n.__rank = seat?.rank;
    n.__width = cityWidth(spoken.get(n.id) || 0);
    n.__head = !!seat?.head;
    n.__busy = !!seat && (rendered().forest || !n.sess ? seat.h >= G5.socle + CITY_HEIGHT * BUSY
      : cityWorkShare(n.sess.work_half_hours, Date.now()) >= BUSY * 100);
    if (!Number.isFinite(n.fx) || !Number.isFinite(n.fy) || !Number.isFinite(n.fz)) {
      n.x = n.fx = p.x; n.y = n.fy = p.y; n.z = n.fz = p.z;
      n.vx = n.vy = n.vz = 0;
      moves = true;
    } else if (Math.abs(n.fx - p.x) + Math.abs(n.fy - p.y) + Math.abs(n.fz - p.z) > 0.05) moves = true;
  }
  for (const v of graph.tviz.values()) dressThread(v);   // the ring of threads the human writes in
  graph.g5 = d;
  // where the glide ends, for a framing asked while it runs
  graph.g5End = () => (d.gliding ? lay(d.memoire, now + GLIDE.ms) : d);
  updateIslands();
  drawGround(entry.sessions, d, graph.g5End, spoken);
  // New data already restart the engine; otherwise the restart waits for the library to have
  // set up its simulation (restarting before made the frame fail).
  if (moves && !graph.donneesNeuves) {
    clearTimeout(graph.g5T);
    graph.g5T = setTimeout(() => { if (graph.G) graph.G.d3ReheatSimulation(); }, 30);
  }
  graph.donneesNeuves = false;
}

/** Frames the current layout, where its nodes are going. */
export function frameLayout(/** @type {number} */ ms) {
  const g = /** @type {any} */ (graph);
  g.elevationDue = true;   // the view changes: it takes its own angle, wherever one had turned
  g.userMoved = false;
  if (g.g5) frameOn(g.g5End ? g.g5End() : g.g5, ms);
}

/**
 * Lays out again on its own while something glides.
 * @param {boolean} gliding
 */
function scheduleGlide(gliding) {
  clearTimeout(graph.decayT);
  if (!gliding) return;
  graph.decayT = setTimeout(() => {
    if (!graph.G || current !== 'reseau') return;   // the next view read resumes
    if (graph.dragging) { scheduleGlide(gliding); return; }
    setG5();
  }, GLIDE_STEP_MS);
}

/**
 * Frames the layout `d` in `ms`, where its nodes will be rather than where they are.
 * @param {Layout} d @param {number} ms
 */
function frameOn(d, ms) {
  const was = graph.g5, places = [];
  for (const n of graph.nodes.values()) {
    const p = d.sessions.get(n.id) || d.fils.get(n.id) || d.humains.get(n.id);
    if (!p) continue;
    places.push([n, n.x, n.y, n.z, n.__g5]);
    n.x = p.x; n.y = p.y; n.z = p.z; n.__g5 = { x: p.x, y: p.y, z: p.z };
  }
  graph.g5 = d;
  frameView(false, ms);
  graph.g5 = was;
  for (const [n, x, y, z, g5] of places) { n.x = x; n.y = y; n.z = z; n.__g5 = g5; }
}

/**
 * When the simulation stops: each G5 node has its exact place (at one frame per second, the
 * slide has not always finished); true if a restart was needed to place it.
 */
export function finishG5() {
  if (!graph.G) return false;
  let remainder = false;
  for (const n of graph.nodes.values()) {
    const c = n.__g5;
    if (!c || !Number.isFinite(n.fx)) continue;
    if (Math.abs(n.fx - c.x) + Math.abs(n.fy - c.y) + Math.abs(n.fz - c.z) > 0.05) {
      n.fx = c.x; n.fy = c.y; n.fz = c.z; remainder = true;
    }
  }
  if (remainder) graph.G.d3ReheatSimulation();
  return remainder;
}

/**
 * The shaft of a session, at each frame: from ground to its head (the node is at the head
 * center).
 * @param {any} v the three objects of one session: the 3D library has no types
 */
export function setColumn(v) {
  if (!v.colonne) return;
  v.colonne.visible = true; v.aretes.visible = (!v.unite || !!/** @type {any} */ (DA).gardeFut);
  if (v.socle) v.socle.visible = true;
  if (v.colArmature) { v.colArmature.base.visible = true; v.colArmature.cap.visible = true; }
  const head = columnHead(0).ts * 0.42;
  const hc = Math.max(0.5, (Number.isFinite(v.n.y) ? v.n.y : 0) - head);
  const w = rendered().forest ? CITY_WIDTHS[v.n.__rank || 0] : v.n.__width || cityWidth(0);
  v.colonne.position.y = -head; v.colonne.scale.set(w, hc, w);
  v.aretes.position.y = -head; v.aretes.scale.set(w, hc, w);
  if (v.socle) { v.socle.position.y = 0.3 - (Number.isFinite(v.n.y) ? v.n.y : 0); }
  if (v.colArmature) {
    v.colArmature.base.position.y = 0.55 - (Number.isFinite(v.n.y) ? v.n.y : 0);
    v.colArmature.cap.position.y = -head;
  }
  if (v.unite) {
    const R = graph.g5 && graph.g5.regle;
    v.unite.poser(Number.isFinite(v.n.y) ? v.n.y : 0, head, R ? R.socle + R.hmax : hc, performance.now(), !!v.travaille && !REDUCED);
  }
}
