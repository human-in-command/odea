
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
 * Local typedef avoids a strict-check cycle with network-update-nodes.js.
 * @typedef {{ handle: string, name?: string, display_name?: string, invite?: boolean, teammate?: boolean }} TellingLike
 */
/**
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
 *   humains: Array<UiHuman & { teamThreadIds?: number[] }>,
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
 * @type {RebuildGraph}
 */
const g = /** @type {RebuildGraph} */ (/** @type {unknown} */ (graph));

/**
 * @typedef {object} ContextNote
 * @property {boolean} contextChanged
 * @property {boolean} resetLayout
 * @property {boolean} applyReset
 */

/**
 * @typedef {object} OverviewRead
 * @property {NetworkOverview} ov
 * @property {Record<string, any> | null | undefined} w
 * @property {NetworkLayers | null} layers
 * @property {UiSession[]} sessions
 * @property {Array<UiThread & { partage?: UiThread['sharing'], __temp?: number, __viv?: number }>} threadList
 * @property {Array<UiHuman & { teamThreadIds?: number[] }>} humans
 * @property {Array<UiGuest & { invite: boolean }>} guests
 * @property {number | null} [cut]
 * @property {boolean} [isReplay]
 * @property {unknown} [b2Model]
 */

// Key overview filter mode per response object so intermediate replays never consume a mode switch.
/** @type {WeakMap<object, string>} */
const overviewModes = new WeakMap();

/**
 * @param {NetworkOverview | null | undefined} ov
 * @param {string} mode
 */
export function noteOverviewMode(ov, mode) {
  if (ov && typeof ov === 'object') overviewModes.set(ov, mode);
}

/**
 * @param {NetworkOverview | null | undefined} rawOv
 * @returns {ContextNote}
 */
export function noteContext(rawOv) {
  // Clear pins on filter switch so filtered-out islands vanish instead of ghosting.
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
 * @param {NetworkOverview} rawOv
 * @returns {OverviewRead}
 */
export function readOverview(rawOv) {
  g.rawOv = rawOv;
  const ov = rawOv;
  keepPlaces(!!rendered().city);
  const w = sceneWindow(ov.window);
  const slice = replaySlice(ov.window, replayCut(), Date.now());
  markThen((w && w.sessions) || [], rendered().city && slice ? slice.finMs : null, Date.now());
  setCityTexts(!!rendered().city);
  const layers = activeLayers(ov);
  /** @type {UiSession[]} */
  const sessions = [];
  const shadeOf = ov.shades || {};
  for (const s of (w && w.sessions) || []) {
    /** @type {UiSession & {shade?: number}} */ (s).shade = shadeOf[s.code];
    if (!layers || nodeVisibleUnderLayers({ sess: s }, layers)) sessions.push(s);
  }
  /** @type {OverviewRead['threadList']} */
  const threadList = [];
  for (const t of (w && w.threads) || []) {
    if (!layers || nodeVisibleUnderLayers({ fil: t }, layers)) threadList.push(t);
  }
  g.sceneThreads = threadList;
  const humans = (w && w.humans) || [];
  g.humains = humans;
  // Keep guests out of graph.humains so they never trigger human-at-center rules.
  /** @type {Array<UiGuest & { invite: boolean }>} */
  const guests = ((w && w.guests) || []).map((/** @type {UiGuest} */ x) => ({ ...x, invite: true }));
  g.invites = guests;
  return { ov, w, layers, sessions, threadList, humans, guests };
}

/**
 * @param {OverviewRead} R
 * @returns {TeammatesRead}
 */
export function collectTeammates(R) {
  const { ov, layers, sessions, threadList, humans } = R;
  const b2Model = layers ? collectB2SharingModel(ov, sessions, threadList) : null;
  g.b2Model = b2Model;
  const teammates = [];
  const teammateTeamsByHandle = new Map();
  const teammateThreadsByHandle = new Map();
  const teammateHasMachineByHandle = new Map();
  const teammatePeerNameByHandle = new Map();
  const teammatePresenceByHandle = new Map();
  const teammateLastMessageByHandle = new Map();
  // Cast because API allows null human_participants while helper types it non-null.
  const humanThreadsByUser = humanThreadIdsByUser(
    /** @type {Parameters<typeof humanThreadIdsByUser>[0]} */ (/** @type {unknown} */ (threadList)));
  if (b2Model && layers) {
    const humanByName = new Map();
    const firstToken = (/** @type {unknown} */ raw) => String(raw || '').trim().toLowerCase().split(/[\s@]+/)[0] || '';
    for (const h of humans) {
      if (h.handle) humanByName.set(String(h.handle).toLowerCase(), h);
      if (h.name) humanByName.set(String(h.name).toLowerCase(), h);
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
 * @param {OverviewRead} R
 * @param {TellingLike[]} telling
 */
export function scaleAndTags(R, telling) {
  const { ov, w, sessions, threadList } = R;
  // Cap human and aggregate ball scale so 7-day volumes do not crush smaller nodes.
  g.thr = (w && w.thresholds) || {};
  for (const t of threadList) { t.__temp = temperature(t, w); t.__viv = threadLiveliness(t, w); }
  g.nmax = sizeScale({ sessions, threads: threadList });
  g.longue = longPeriod(w);
  g.permanentes = new Set([
    ...sessions.map((x) => sessKey(x)),
    ...telling.map((x) => humKey(x)),
    ...threadList.map((t) => 't:' + t.id),
  ]);
  updateCaption(sessions, ov);
}
