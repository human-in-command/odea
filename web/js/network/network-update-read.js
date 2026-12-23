/*
 * Odea v2 — the user's interface, network-update-read.js:
 * the phases of a Network scene rebuild that read the overview: what changed (period, context,
 * layers), the read itself (window, sessions, threads, humans, guests), the teammates of the
 * active sharing, and the common size scale with the permanent labels. Each phase writes
 * its part of the shared scene state (`graph`) and hands over what the next phases need.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { activeLayers } from './network-links.js';
import { longPeriod, replaySlice, sizeScale } from './network-pure.js';
import { collectB2SharingModel, nodeVisibleUnderLayers } from '../threads/share-pure.js';
import { getWindowHours, keepPlaces, sceneWindow, threadLiveliness } from './network-view-state.js';
import { replayCut, setCityTexts, temperature } from './network-timeline.js';
import { markThen } from './network-city-places-pure.js';
import { graph } from './network-graph.js';
import { humKey, sessKey } from './network-facts.js';
import { humanThreadIdsByUser } from '../participants/human-presence-pure.js';
import { rendered } from './network-renders.js';
import { updateCaption } from './network-caption.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} UiSession */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThread} UiThread */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewHuman} UiHuman */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewGuest} UiGuest */
/** @typedef {import('./network-view-state.js').NetworkOverview} NetworkOverview */
/** @typedef {import('./network-view-state.js').NetworkLayers} NetworkLayers */
/** @typedef {import('./network-scene-state-pure.js').RebuildState} RebuildState */
/** @typedef {import('../../../tests/front/types/api.generated.js').UiUserPresence} UiUserPresence */
/**
 * A human, guest or teammate the scene names: the union `updateGraph` (network-update.js)
 * builds from the read and the teammates. The same shape the node and label phases read
 * (their `Telling`, network-update-nodes.js); spelled out here instead of imported: a type
 * reference from this module into that one changes how its own typedefs resolve in the
 * strict check.
 * @typedef {{ handle: string, name?: string, display_name?: string, invite?: boolean, teammate?: boolean }} TellingLike
 */
/**
 * What `collectTeammates` returns: the teammates and what is known of them. The same shape
 * the node and label phases read (their `Teammates`, network-update-nodes.js and
 * network-update-labels.js); spelled out here for the same reason as `TellingLike`.
 * @typedef {object} TeammatesRead
 * @property {Array<{ handle: string, name?: string, display_name?: string, has_machine?: boolean,
 *   teammate?: boolean, standalone?: boolean, teams?: unknown, presence?: UiUserPresence | null,
 *   last_message_at?: string | null, last_message_since_s?: number | null, user_id?: number | null,
 *   teamThreadIds?: number[], messages?: number, threads?: Array<{ thread_id?: number,
 *   member?: boolean, messages?: number, series?: number[] | null }> | null }>} teammates
 * @property {unknown} b2Model
 * @property {Map<string, unknown>} teammateTeamsByHandle
 * @property {Map<string, Set<number>>} teammateThreadsByHandle
 * @property {Map<string, boolean>} teammateHasMachineByHandle
 * @property {Map<string, string>} teammatePeerNameByHandle
 * @property {Map<string, unknown>} teammatePresenceByHandle
 * @property {Map<string, { at: string | null, sinceS: number | null }>} teammateLastMessageByHandle
 */
/** @import {SceneNode} from '../../../tests/front/types/network-scene.js' */

/**
 * The scene graph as the rebuild reads and writes it: `SceneGraph` (network-facts.js) with
 * the fields the rebuild phases own, absent from the literal of network-graph.js (they are
 * set at runtime; the writer of each field is named on it). Same object as `graph`, no
 * copy; the double cast follows `sceneGraph()` (network-facts.js).
 * @typedef {import('./network-facts.js').SceneGraph & {
 *   ok: boolean | null,
 *   decision: RebuildState,
 *   differe: boolean,
 *   dernierOv: NetworkOverview | null,
 *   rawOv: NetworkOverview | null | undefined,
 *   periodH: number | undefined,
 *   contextMode: string | undefined,
 *   shownLayers: string | undefined,
 *   layersChanged: boolean | undefined,
 *   nmax: number,
 *   longue: boolean,
 *   permanentes: Set<string> | null,
 *   humains: Array<UiHuman & { display_name?: string, is_me?: boolean, teamThreadIds?: number[] }>,
 *   hlNode: SceneNode | null | undefined,
 *   absents: number,
 *   framed: boolean | undefined,
 *   fitT: number | undefined,
 *   cadrageProvisoire: boolean | undefined,
 *   donneesNeuves: boolean | undefined,
 *   sig: string | undefined,
 *   decayT: number | undefined,
 *   stepFrom: NetworkOverview | null | undefined,
 *   stepTurn: number | undefined,
 *   g5Memory: unknown,
 *   ilesSig: unknown,
 *   ilesStyle: unknown,
 * }} RebuildGraph
 */

/**
 * The scene graph typed for the rebuild (`RebuildGraph`): the same object as `graph`
 * (network-graph.js), no copy; the double cast follows `sceneGraph()` (network-facts.js).
 * @type {RebuildGraph}
 */
const g = /** @type {RebuildGraph} */ (/** @type {unknown} */ (graph));

/**
 * What `noteContext` returns: whether the Work / Personal context or the period changed
 * since the last rendering, and whether the reset it asks for applies now.
 * @typedef {object} ContextNote
 * @property {boolean} contextChanged
 * @property {boolean} resetLayout
 * @property {boolean} applyReset
 */

/**
 * What `readOverview` returns, and what the phases after it add: `cut`, `isReplay` and
 * `b2Model` are set by `updateGraph` (network-update.js) between the read and the node
 * builders; `__temp` and `__viv` by `scaleAndTags` below.
 * @typedef {object} OverviewRead
 * @property {NetworkOverview} ov
 * @property {Record<string, any> | null | undefined} w the window as `sceneWindow` shrinks it (an open record, network-view-state.js)
 * @property {NetworkLayers | null} layers
 * @property {UiSession[]} sessions
 * @property {Array<UiThread & { partage?: UiThread['sharing'], __temp?: number, __viv?: number }>} threadList
 * @property {Array<UiHuman & { display_name?: string, is_me?: boolean, teamThreadIds?: number[] }>} humans
 *   (`display_name`, `is_me` and `teamThreadIds` are not in the contract's `UiOverviewHuman`:
 *   `is_me` and `display_name` are read below although the server never sends them on a
 *   window human; `teamThreadIds` is set below on the humans the sharing model knows)
 * @property {Array<UiGuest & { invite: boolean }>} guests
 * @property {number | null} [cut]
 * @property {boolean} [isReplay]
 * @property {unknown} [b2Model]
 */

// The Work / Personal mode each overview read was filtered under: the scene resets its
// layout when a read of another mode arrives, not when the selector moves (a replay of the
// previous read in between must not consume the change).
/** @type {WeakMap<object, string>} */
const overviewModes = new WeakMap();

/**
 * Notes the mode `ov` was read under (network.js, at each overview read).
 * @param {NetworkOverview | null | undefined} ov
 * @param {string} mode
 */
export function noteOverviewMode(ov, mode) {
  if (ov && typeof ov === 'object') overviewModes.set(ov, mode);
}

/**
 * Period, Work / Personal context and layers: what changed since the last rendering.
 * @param {NetworkOverview | null | undefined} rawOv
 * @returns {ContextNote}
 */
export function noteContext(rawOv) {
  // Did the period or the Work / Personal context filter change since the last rendering?
  // On a filter switch, filtered-out islands must vanish at once (no fading ghost)
  // and the crown must tighten and reframe around what remains.
  const noted = rawOv && overviewModes.has(rawOv) ? overviewModes.get(rawOv) : undefined;
  const ctxMode = noted !== undefined ? noted : g.contextMode;
  const hours = getWindowHours();
  const periodChanged = g.periodH !== undefined && g.periodH !== hours;
  const contextChanged = g.contextMode !== undefined && g.contextMode !== ctxMode;
  g.periodH = hours;
  if (!g.dragging) g.contextMode = ctxMode;
  const shownLayers = JSON.stringify(activeLayers(rawOv));
  if (g.shownLayers !== undefined && g.shownLayers !== shownLayers) g.layersChanged = true;
  g.shownLayers = shownLayers;
  const resetLayout = periodChanged || contextChanged;
  const applyReset = resetLayout && !g.dragging;
  if (applyReset) {
    for (const n of g.nodes.values()) {
      delete n.fx; delete n.fy; delete n.fz;
    }
    g.epingles.clear(); g.mobiles.clear();
  }
  return { contextChanged, resetLayout, applyReset };
}

/**
 * The read of the overview: reduced window, visible sessions and threads, humans, guests.
 * @param {NetworkOverview} rawOv
 * @returns {OverviewRead}
 */
export function readOverview(rawOv) {
  // The read for deferred drag replays (the Work / Personal filter applies on the server).
  g.rawOv = rawOv;
  const ov = rawOv;
  // on 7 days and more, the scene draws the reduced period: a "N ended" ball per repository,
  // limited threads; 3 h and 24 h, the period as is (`network-pure.shrinkWindow`).
  // the forest keeps the stems of those that ended
  keepPlaces(!!rendered().city, !!rendered().forest);
  const w = sceneWindow(ov.window);
  const slice = replaySlice(ov.window, replayCut(), Date.now());
  markThen((w && w.sessions) || [], rendered().city && slice ? slice.finMs : null, Date.now());
  setCityTexts(!!rendered().city);
  const layers = activeLayers(ov);
  /** @type {UiSession[]} */
  const sessions = [];
  for (const s of (w && w.sessions) || []) {
    if (!layers || nodeVisibleUnderLayers({ sess: s }, layers)) sessions.push(s);
  }
  /** @type {OverviewRead['threadList']} */
  const threadList = [];
  for (const t of (w && w.threads) || []) {
    if (!layers || nodeVisibleUnderLayers({ fil: t }, layers)) threadList.push(t);
  }
  g.sceneThreads = threadList;
  const humans = (w && w.humans) || [];
  // the user's humans, to name the 1:1 thread.
  g.humains = humans;
  // code gateway guests: nodes at the level of humans (same shape, same place), amber;
  // outside `graph.humains` (neither the user at the center, nor "the human writes here").
  /** @type {Array<UiGuest & { invite: boolean }>} */
  const guests = ((w && w.guests) || []).map((/** @type {UiGuest} */ x) => ({ ...x, invite: true }));
  g.invites = guests;
  return { ov, w, layers, sessions, threadList, humans, guests };
}

/**
 * Teammates and standalone cross-team peers of the active sharing, and what is known of them.
 * @param {OverviewRead} R
 * @returns {TeammatesRead}
 */
export function collectTeammates(R) {
  const { ov, layers, sessions, threadList, humans } = R;
  // Teammates and standalone cross-team peers from active sharing.
  const b2Model = layers ? collectB2SharingModel(ov, sessions, threadList) : null;
  g.b2Model = b2Model;
  const teammates = [];
  const teammateTeamsByHandle = new Map();
  const teammateThreadsByHandle = new Map();
  const teammateHasMachineByHandle = new Map();
  const teammatePeerNameByHandle = new Map();
  const teammatePresenceByHandle = new Map();
  const teammateLastMessageByHandle = new Map();
  // Threads each human joined or wrote in, by user id: links a teammate to their shared threads
  // even when they run no agent of their own. The cast: the contract allows
  // `threads[].human_participants` to be null, which the function reads as absent (its own
  // type, outside this lot, does not spell that null out).
  const humanThreadsByUser = humanThreadIdsByUser(
    /** @type {Parameters<typeof humanThreadIdsByUser>[0]} */ (/** @type {unknown} */ (threadList)));
  if (b2Model && layers) {
    const humanByName = new Map();
    const firstToken = (/** @type {unknown} */ raw) => String(raw || '').trim().toLowerCase().split(/[\s@]+/)[0] || '';
    for (const h of humans) {
      if (h.is_me) continue;
      if (h.handle) humanByName.set(String(h.handle).toLowerCase(), h);
      if (h.name) humanByName.set(String(h.name).toLowerCase(), h);
      if (h.display_name) humanByName.set(String(h.display_name).toLowerCase(), h);
      const tok = firstToken(h.name || h.handle);
      if (tok && !humanByName.has(tok)) humanByName.set(tok, h);
    }
    const teamRefById = new Map();
    for (const team of ov.teams || []) {
      if (team) teamRefById.set(team.id, { id: team.id, name: team.name, organization: team.organization_name });
    }
    for (const peer of b2Model.peers) {
      if (!layers.teams && !peer.standalone) continue;
      const existing = humanByName.get(String(peer.handle || '').toLowerCase())
        || humanByName.get(String(peer.name || '').toLowerCase())
        || humanByName.get(firstToken(peer.name));
      const teamRefs = peer.teamIds.map((id) => teamRefById.get(id)).filter(Boolean);
      const known = peer.userId != null ? humanThreadsByUser.get(peer.userId) : undefined;
      const peerThreadIds = known ? [...known] : [];
      if (existing) {
        teammatePresenceByHandle.set(existing.handle, peer.presence || null);
        teammateLastMessageByHandle.set(existing.handle, {
          at: peer.lastMessageAt || null,
          sinceS: peer.lastMessageSinceS ?? null,
        });
        if (peerThreadIds.length) teammateThreadsByHandle.set(existing.handle, new Set(peerThreadIds));
        existing.teamThreadIds = [...new Set([...(existing.teamThreadIds || []), ...peerThreadIds])];
        teammateTeamsByHandle.set(existing.handle, teamRefs);
        teammateHasMachineByHandle.set(existing.handle, peer.hasMachine);
        teammatePeerNameByHandle.set(existing.handle, peer.name);
        continue;
      }
      teammates.push({
        handle: peer.handle,
        name: peer.name,
        display_name: peer.name,
        has_machine: peer.hasMachine,
        teammate: true,
        standalone: peer.standalone,
        teams: teamRefs,
        presence: peer.presence || null,
        last_message_at: peer.lastMessageAt || null,
        last_message_since_s: peer.lastMessageSinceS ?? null,
        user_id: peer.userId,
        teamThreadIds: peerThreadIds,
        messages: 0,
        threads: [],
      });
    }
  }
  return { b2Model, teammates, teammateTeamsByHandle, teammateThreadsByHandle, teammateHasMachineByHandle,
    teammatePeerNameByHandle, teammatePresenceByHandle, teammateLastMessageByHandle };
}

/**
 * The common size scale, the temperatures, the permanent labels and the legend.
 * @param {OverviewRead} R
 * @param {TellingLike[]} telling
 */
export function scaleAndTags(R, telling) {
  const { ov, w, sessions, threadList } = R;
  // The common size scale: nmax = the largest volume of the period, sessions and threads
  // together: the same scale whatever the period. The human no longer counts (over 7 days
  // they set the scale and crushed everything), nor does an aggregated ball; their size is
  // capped there. State thresholds follow.
  g.thr = (w && w.thresholds) || {};
  for (const t of threadList) { t.__temp = temperature(t, w); t.__viv = threadLiveliness(t, w); }
  g.nmax = sizeScale({ sessions, threads: threadList });
  g.longue = longPeriod(w);
  // every session, human and drawn thread (open) carries its name, not only those speaking
  // now.
  g.permanentes = new Set([
    ...sessions.map((x) => sessKey(x)),
    ...telling.map((x) => humKey(x)),
    ...threadList.map((t) => 't:' + t.id),
  ]);
  updateCaption(sessions, ov);
}
