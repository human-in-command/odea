/*
 * Odea v2 — the user's interface, network-facts.js:
 * small facts the Network view reads from its sessions and humans: the key of a node, the
 * threads drawn around it, the handoff trace, the "recent" window. Stateless: reads
 * `graph`, owns nothing.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { $, h } from '../core/core.js';
import { drawnHumanThreadCount, drawnSessionThreadCount, drawnThreadCounts } from './network-pure.js';
import { graph } from './network-graph.js';
import { replayCut } from './network-timeline.js';
import { tn } from '../i18n/i18n-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} UiSession */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThread} UiThread */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThresholds} UiThresholds */
/** @typedef {import('./network-birth.js').VizEntry} VizEntry */
/**
 * An island of the scene (`graph.iles`), one of two shapes. A G5 island (`PlateIsland`) carries its layout
 * record (`il`, built outside this lot) and its plate (`plaque`, `w` × `h`). A shared-model island (`perimeter`)
 * or a floor (`il: null`) has none of them. `grp`, `ground`, `plaque` and `opacities` are three.js objects
 * (library objects, built by network-islands.js and network-perimeter.js).
 * @typedef {{ il: IslandLayout, grp: any, ground: any, built: any, opacities: any, plaque: any, onScreen?: {g: number, d: number, h2: number, b: number}|null, w: number, h: number, perimeter?: undefined }} PlateIsland
 * @typedef {{ repo: string, fade?: number, [key: string]: any }} IslandLayout the layout record of a G5 island (network-g5-islands-pure.js, outside this lot): open, its other fields are read where they are used
 * @typedef {{ il?: null, grp: any, onScreen?: null, plaque?: undefined, w?: undefined, h?: undefined, ground?: undefined, built?: undefined, opacities?: undefined, perimeter?: { showTeams: boolean, showOrg: boolean } }} FloorIsland
 * @typedef {PlateIsland | FloorIsland} Island
 */
/** @typedef {{ update: (counts: Record<string, number>, replaying: boolean) => void }} FilterBar the calls the scene makes on the filter bar */
/**
 * The window of the period as the Network view hands it to its modules: the record that
 * `filteredWindow` returns (network-view-state.js, outside this lot), built from the server's
 * window. It is `any` at these boundaries because that record is open (its fields are added
 * at runtime); inside the modules it is read as the contract's `UiOverviewWindow`.
 * @typedef {any} ReadWindow
 */
/**
 * A session of that window as the engine hands it over: an open record (its `threads` may be
 * absent or null on the wire); the modules that read it check what they use.
 * @typedef {any} ReadSession
 */

/**
 * A session of the scene: the server session (`UiOverviewSession`), with the marks the scene
 * adds to it. `__then` is the state at the replayed instant (set in a replay only);
 * `unborn` is set when the session did not exist yet then.
 * @typedef {UiSession & { __then?: { works: boolean, unborn?: boolean }, __inOpenSharedThread?: boolean }} SceneSession
 */

/**
 * A node of the scene (`graph.nodes`, keyed by its id): a session, a thread (`fil`), a human
 * or a guest, with the position and the pins the force simulation writes. `sess` is the
 * server session of a session node. The id is a key string (`sessKey`, `humKey`, `t:<thread>`).
 * @typedef {object} SceneNode
 * @property {string} id
 * @property {number} x
 * @property {number} y
 * @property {number} z
 * @property {number} [vx]
 * @property {number} [vy]
 * @property {number} [vz]
 * @property {number|null} [fx] pinned position, when pinned
 * @property {number|null} [fy]
 * @property {number|null} [fz]
 * @property {SceneSession | null} [sess]
 * @property {boolean} [fil] a thread (a diamond)
 * @property {boolean} [humain] a human
 * @property {boolean} [invite] a human invited to the thread
 * @property {boolean} [teammate] a teammate
 * @property {boolean} [__inOpenSharedThread] the node sits in a shared thread that is open
 * @property {boolean} [__lit] a tower at work in the city (network-loop.js)
 * @property {{ x: number, z: number }} [__g5] the node's place on the G5 plate (network-g5-facts.js)
 */

/**
 * A line of the scene (`graph.links`, keyed `t<thread>|<node>`): the thread it belongs to, its
 * two ends, and the marks of its drawing. `__lineObj` is the three.js line (a library object,
 * owned by network-links.js).
 * @typedef {object} SceneLink
 * @property {SceneNode} source
 * @property {SceneNode} target
 * @property {number} [__tid] the thread id
 * @property {number} [__shown] the step of its fade
 * @property {any} [__lineObj] the three.js line
 */

/**
 * The scene graph of network-graph.js (`graph`), as the modules of the Network view read and
 * set it. The object literal of network-graph.js does not spell out the fields the modules set
 * at runtime, so they are listed here with the module that writes each one. A field typed
 * `any` is one whose value is a library object (the renderer, three.js objects), or an open
 * record built outside this lot; the reason is given on the field.
 * @typedef {object} SceneGraph
 * @property {Map<string, SceneNode>} nodes
 * @property {Map<string, SceneLink>} links
 * @property {Set<string>} epingles nodes pinned (network-init.js, network-islets.js, network-update-read.js)
 * @property {Set<string>} mobiles nodes moving on the arrival (network-arrival.js)
 * @property {Set<string>} nouveaux new nodes waiting for their check (network-frame.js)
 * @property {Set<string>|null} idsConnus the node ids at the previous rebuild (network-arrival.js)
 * @property {Set<string>} lkeysConnus the line keys at the previous rebuild (network-arrival.js)
 * @property {number|undefined} nouveauxT1 timer of the first check (network-arrival.js)
 * @property {number|undefined} nouveauxT2 timer of the second check (network-arrival.js)
 * @property {boolean|undefined} userMoved the user has moved the camera (network-init.js, network-g5.js)
 * @property {boolean|undefined} dragging a node is being dragged (network-init.js)
 * @property {UiThread[]|null} sceneThreads the threads drawn now (network-update-read.js)
 * @property {Partial<UiThresholds>|undefined} thr the server thresholds (network-update-read.js, network.js)
 * @property {SceneNode|null} hoverNode the node under the pointer (network-pointer.js)
 * @property {Array<{ handle: string, active?: boolean, thread_id?: number }>|undefined} invites the invitations (network-update-read.js)
 * @property {Map<string, HTMLElement>} labels the label element of each node or thread, by key (network-update-labels.js; created in network-toolbar.js)
 * @property {HTMLElement} labelLayer the element holding the labels (network-toolbar.js)
 * @property {UiSession[]|undefined} sessionsEtiquetees the sessions with a label (network-update-labels.js)
 * @property {boolean|undefined} updating the labels are being rebuilt (network-update-labels.js)
 * @property {ReturnType<typeof import('../threads/share-pure.js').collectB2SharingModel> | null | undefined} b2Model the shared-sharing model, or null when sharing is off (network-update-read.js)
 * @property {HTMLElement|null|undefined} b2OrgEl the organization label of the shared model (network-perimeter.js)
 * @property {Array<{ sprite: any, w: number, h: number }>} b2Badges the badges of the shared model (network-perimeter.js; reset in network-islands.js). `sprite`: a three.js sprite, a library object.
 * @property {{ grp: any, els: any[], x: number, z: number } | null | undefined} regleG5 the G5 rule (network-islands.js). `grp`: a three.js group, a library object; `els`: its three.js elements.
 * @property {Array<Island>} iles the islands (network-islands.js, network-perimeter.js)
 * @property {any} g5 the G5 plates and layout (network-g5.js): the record of layoutG5 in network-g5-layout-pure.js, open (it gains `gliding`, `memoire`, `b2`…).
 * @property {Map<string, VizEntry & Record<string, any>>} aviz the session visuals, by ball key (network-viz.js). Each kind adds its own fields (`sph`, `halo`, `faces`, `ring`…, listed where network-viz.js sets them), so the record stays open.
 * @property {Map<string, VizEntry & Record<string, any>>} hviz the human visuals, by human key (network-viz.js). Same open fields as `aviz`.
 * @property {Map<string, VizEntry & Record<string, any>>} tviz the thread visuals, by diamond key `t:<id>` (network-viz.js). Same open fields as `aviz`.
 * @property {FilterBar} filterBar the filter bar of the toolbar (network-toolbar.js; the element is network-filter.js's createFilterBar, of which the scene calls `update`)
 * @property {any} G the 3D renderer, a library object (network-init.js)
 * @property {any} V the three.js namespace the scene loads (network-init.js)
 * @property {HTMLElement|null|undefined} host the scene element (network-init.js)
 */
/**
 * The scene graph (`graph`, network-graph.js) as the Network view modules type it. The cast
 * goes through `unknown` because `graph`'s literal lacks the fields set at runtime (see
 * `SceneGraph`); the value is the same object, no copy.
 * @returns {SceneGraph}
 */
export function sceneGraph() { return /** @type {SceneGraph} */ (/** @type {unknown} */ (graph)); }

/** The threads of each session, counted once for the threads drawn now. */
let linked = { threads: /** @type {UiThread[]|null} */ (null), isReplay: false, counts: /** @type {Map<string, number>} */ (new Map()) };

/**
 * Drawn threads currently linked to session `s` in the active scene.
 * @param {UiSession} s a session of the scene
 * @returns {any} the count (number); open so that the tooltip's optional `drawnThreads`
 *   parameter, typed in network-curve-pure.js, accepts it
 */
export function sessionDrawnThreads(s) {
  const threads = sceneGraph().sceneThreads, isReplay = replayCut() !== null;
  if (!threads || !s?.code) return drawnSessionThreadCount(s, threads, isReplay);
  // each read of the overview brings a new list
  if (linked.threads !== threads || linked.isReplay !== isReplay) linked = { threads, isReplay, counts: drawnThreadCounts(threads, isReplay) };
  return linked.counts.get(s.code) || 0;
}

/**
 * Threads currently linked to human `x` in the active scene.
 * @param {{ handle?: string, threads?: Array<{ thread_id?: number, member?: boolean }> | null }} x a human of the scene
 * @returns {number}
 */
export function humanDrawnThreads(x) {
  return drawnHumanThreadCount(x, sceneGraph().sceneThreads, replayCut() !== null);
}

/**
 * The key of a session node: the handle keeps the visual identity (agent color), the session
 * code distinguishes the ball; fallback without code: the number, always present. A handoff
 * chain keeps the code of its first session (`chain`): the successor takes over the node,
 * its place and lines, without a node "popping".
 * @param {Pick<UiSession, 'agent_handle' | 'chain' | 'code' | 'session_id'>} s
 * @returns {string}
 */
export function sessKey(s) { return `s:${s.agent_handle}#${s.chain || s.code || s.session_id}`; }

/**
 * The key of a human node: the handle alone: a human has neither session nor code, and the
 * handle name@machine is unambiguous.
 */
/**
 * The key of a human or guest. That of a guest changes with the state of their access: the
 * three node is built once, in its colors; a revocation must redo it (pale) without
 * reloading the page.
 * @param {{ handle: string, invite?: boolean }} x a human or a guest
 * @returns {string}
 */
export function humKey(x) {
  const inv = x && x.invite ? (sceneGraph().invites || []).find((i) => i.handle === x.handle) : null;
  return `h:${x.handle}${inv && !inv.active ? '|clos' : ''}`;
}

/**
 * "handed off 2 times": the trace of a handoff chain.
 * @param {Pick<UiSession, 'handed_off'>} s
 * @returns {string}
 */
export function relayedText(s) {
  const n = s.handed_off || 0;
  return n ? tn('net.relayed_times', n) : '';
}

/**
 * The window of the `recents` counters (minutes), server threshold.
 * @returns {number}
 */
export function recentMin() {
  const thr = sceneGraph().thr || {};
  return thr.recent_min != null ? thr.recent_min : 10;
}
