// @ts-check

import { DEFAULT_NETWORK_LAYERS } from '../threads/share-pure.js';

/**
 * @typedef {object} CockpitState
 * @property {boolean} open
 * @property {string} tab
 *
 * @typedef {object} CockpitStorage
 * @property {(key: string) => string|null} getItem
 * @property {(key: string, value: string) => void} setItem
 */

/** @type {readonly string[]} */
const COCKPIT_TABS = Object.freeze(['layers', 'shared']);
const COCKPIT_TAB_STORE = 'odea.network.cockpit_tab';
/** @type {CockpitState} */
const DEFAULT_COCKPIT_STATE = Object.freeze({ open: false, tab: 'layers' });

/**
 * @param {string|null|undefined} tab
 * @returns {string}
 */
function normalizeCockpitTab(tab) {
  // includes returns false on null/undefined; cast widens the accepted type
  const id = /** @type {string} */ (tab);
  return COCKPIT_TABS.includes(id) ? id : 'layers';
}

// Starts collapsed so 3D scene and thread composer stay unobstructed.
/**
 * @param {string|null} [storedTab]
 * @returns {CockpitState}
 */
export function createCockpitState(storedTab = null) {
  return { open: false, tab: normalizeCockpitTab(storedTab) };
}

/**
 * @param {CockpitState|null|undefined} state
 * @returns {CockpitState}
 */
export function toggleCockpit(state) {
  const cur = state || DEFAULT_COCKPIT_STATE;
  return { open: !cur.open, tab: normalizeCockpitTab(cur.tab) };
}

/**
 * @param {CockpitState|null|undefined} state
 * @param {string|null|undefined} tab
 * @returns {CockpitState}
 */
export function selectCockpitTab(state, tab) {
  return { open: true, tab: normalizeCockpitTab(tab) };
}

/**
 * @param {CockpitState|null|undefined} state
 * @returns {CockpitState}
 */
export function collapseCockpit(state) {
  const cur = state || DEFAULT_COCKPIT_STATE;
  return { open: false, tab: normalizeCockpitTab(cur.tab) };
}

/**
 * @param {Record<string, unknown>|null|undefined} layers
 * @returns {number}
 */
export function activeLayerFilterCount(layers) {
  if (!layers || typeof layers !== 'object') return 0;
  let n = 0;
  for (const [k, def] of Object.entries(DEFAULT_NETWORK_LAYERS)) {
    if (k in layers && Boolean(layers[k]) !== def) n += 1;
  }
  return n;
}

/**
 * @param {Record<string, unknown>|null|undefined} layers
 * @param {number} sharedCount
 * @returns {{sharedCount: number, filteredLayers: number}}
 */
export function cockpitHandleSummary(layers, sharedCount) {
  const count = Number.isFinite(sharedCount) ? Math.max(0, Math.floor(sharedCount)) : 0;
  return {
    sharedCount: count,
    filteredLayers: activeLayerFilterCount(layers),
  };
}

/**
 * @param {CockpitStorage|null|undefined} storage
 * @returns {string}
 */
export function readCockpitTab(storage) {
  try {
    return normalizeCockpitTab(storage ? storage.getItem(COCKPIT_TAB_STORE) : null);
  } catch (e) {
    return 'layers';
  }
}

/**
 * @param {CockpitStorage|null|undefined} storage
 * @param {string|null|undefined} tab
 * @returns {boolean}
 */
export function writeCockpitTab(storage, tab) {
  try {
    if (!storage) return false;
    storage.setItem(COCKPIT_TAB_STORE, normalizeCockpitTab(tab));
    return true;
  } catch (e) {
    return false;
  }
}
