/*
 * Odea v2 — the user's interface, network-view-state.js:
 * Shared state of the Network view (active period, last overview read, visibility layers,
 * filtered scene window, and thread liveliness) along with its localStorage persistence.
 * State variables are only mutated through exported functions of this module.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { now } from '../core/core.js';
import { tp } from '../i18n/i18n-pure.js';
import { DEFAULT_NETWORK_LAYERS } from '../threads/share-pure.js';
import { knownState } from '../activity/activity-pure.js';
import { activitySession, workingOnes } from '../activity/activity.js';
import {
  shrinkWindow, withoutClosedThreads, withoutTerminated, replaySlice,
} from './network-pure.js';
import { computeThreadLiveliness, replayCut } from './network-timeline.js';
import { graph } from './network-graph.js';

/**
 * @typedef {import('./network-ended-pure.js').SceneWindow} SceneWindow
 * @typedef {import('./network-ended-pure.js').Slice} Slice
 * @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} UiSession
 * @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewThread} UiThread
 * @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewWindow} UiWindow
 * @typedef {{ projects: boolean, teams: boolean, organization: boolean, sharedOnly: boolean }} NetworkLayers
 * @typedef {Omit<import('../../../tests/front/types/api.generated.js').UiOverviewResponse, 'teams'> & { teams?: Array<import('../../../tests/front/types/api.generated.js').UiOverviewTeam & { organization_name?: string }> | null }} NetworkOverview
 */

/** @type {{ ov: NetworkOverview } | null} */
let dataClean = null;

/** @returns {NetworkOverview | null} */
export function filteredOverview() {
  return dataClean ? dataClean.ov : null;
}

/** @returns {UiWindow | null | undefined} */
export function filteredWindow() {
  const ov = filteredOverview();
  return ov ? ov.window : null;
}

/** @param {NetworkOverview | null} ov */
export function setOverviewData(ov) {
  dataClean = ov ? { ov } : null;
}

export const WINDOW_HS = [24];
export const WINDOW_LABEL = {
  3: '3 h',
  24: '24 h',
  get 168() { return tp('net.win_7d'); },
  get 720() { return tp('net.win_30d'); },
  get 0() { return tp('net.win_all'); },
};
const WINDOW_STORE = 'odea.window_h';
let windowCleanH = 24;
try {
  const stored = parseInt(localStorage.getItem(WINDOW_STORE) || '', 10);
  if (WINDOW_HS.includes(stored)) windowCleanH = stored;
} catch (e) { /* localStorage refused: the default period holds */ }

/** @returns {number} */
export function getWindowHours() {
  return windowCleanH;
}

/** @param {number} hours */
export function setWindowHours(hours) {
  if (hours === windowCleanH) return false;
  windowCleanH = hours;
  try { localStorage.setItem(WINDOW_STORE, String(hours)); } catch (e) { /* same */ }
  return true;
}

/** @returns {string} */
export function periodLabel() {
  return /** @type {Record<number, string>} */ (WINDOW_LABEL)[windowCleanH] || '24 h';
}

const LAYERS_STORE = 'odea.network.layers';
/** @type {NetworkLayers} */
let networkLayers = { ...DEFAULT_NETWORK_LAYERS };
try {
  const saved = JSON.parse(localStorage.getItem(LAYERS_STORE) || 'null');
  if (saved && typeof saved === 'object') {
    networkLayers = {
      projects: saved.projects !== false,
      teams: saved.teams !== false,
      organization: saved.organization !== false,
      sharedOnly: Boolean(saved.sharedOnly),
    };
  }
} catch (e) { /* defaults hold */ }

/**
 * Active layer toggles for the Network view.
 * @returns {NetworkLayers}
 */
export function getNetworkLayers() {
  return { ...networkLayers };
}

/**
 * @param {string} key
 * @param {boolean} value
 * @returns {boolean}
 */
export function setNetworkLayerState(key, value) {
  if (!(key in DEFAULT_NETWORK_LAYERS)) return false;
  networkLayers = { ...networkLayers, [key]: Boolean(value) };
  try { localStorage.setItem(LAYERS_STORE, JSON.stringify(networkLayers)); } catch (e) { /* storage refused */ }
  return true;
}

/** @type {UiWindow | null | undefined} */
let sceneSrc = null;
/** @type {number | null} */
let cutScene = null;
let workScene = '';
/** @type {UiWindow | null | undefined} */
let sceneOut = null;

let placesKept = false;
let endedKept = false;

/**
 * Whether the rendering keeps its places over the whole period: a replay then draws every
 * session of the period at every instant, and only what they wear changes.
 *
 * @param {boolean} kept
 * @param {boolean} [ended] whether every session of the period stays drawn, live too, the
 *   ended ones and those of closed threads included: the same places live and in replay
 */
export function keepPlaces(kept, ended = false) {
  placesKept = kept;
  endedKept = ended;
}

/** The whole period of a replay slice taken at its start, up to the present instant. */
const upToNow = (/** @type {Slice} */ start) => ({ debutMs: start.debutMs, finMs: now() });

/**
 * @param {UiWindow | null | undefined} w
 * @returns {UiWindow | null | undefined}
 */
export function sceneWindow(w) {
  const activeOnes = workingOnes();
  const inWork = new Set(
    ((w && w.sessions) || [])
      .filter((s) => (
        s.session_id != null && (activeOnes
          ? activeOnes.has(s.session_id)
          : knownState(((/** @type {{ activity?: import('../../../tests/front/types/api.generated.js').SessionActivityView | null }} */ (activitySession(s.session_id) || {})).activity)) === 'working')
      ))
      .map((s) => s.code),
  );
  const key = [placesKept, endedKept, ...[...inWork].sort()].join(',');
  const cut = replayCut();
  if (w !== sceneSrc || cut !== cutScene || key !== workScene) {
    sceneSrc = w;
    cutScene = cut;
    workScene = key;
    const slice = replaySlice(w, cut, now());
    const start = replaySlice(w, 0, now());
    const present = (endedKept || (placesKept && slice)) && start ? upToNow(start) : slice;
    // a session kept as at work stays, whatever became of its threads
    const staying = endedKept ? new Set(((w && w.sessions) || []).map((s) => s.code)) : inWork;
    sceneOut = w ? shrinkWindow(withoutClosedThreads(withoutTerminated(w, present), staying, slice)) : w;
  }
  return sceneOut;
}

/**
 * Every session of the period, whatever the view draws of them: the ones that take a seat in
 * the city and the forest, so that the first view opened decides nothing.
 *
 * @param {SceneWindow | null | undefined} w
 * @returns {UiSession[]}
 */
export function periodSessions(w) {
  if (!w) return [];
  const slice = replaySlice(w, replayCut(), now());
  const start = replaySlice(w, 0, now());
  const present = start ? upToNow(start) : slice;
  const all = new Set((w.sessions || []).map((s) => s.code));
  return shrinkWindow(withoutClosedThreads(withoutTerminated(w, present), all, slice))?.sessions || [];
}

/**
 * @param {Partial<UiThread>} t
 * @param {SceneWindow | null | undefined} [w]
 * @returns {number}
 */
export function threadLiveliness(t, w = filteredWindow()) {
  return computeThreadLiveliness(t, w, graph.thr);
}
