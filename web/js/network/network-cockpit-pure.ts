import { DEFAULT_NETWORK_LAYERS } from '../threads/share-pure.ts';

export interface CockpitState {
  open: boolean;
  tab: string;
}
export interface CockpitStorage {
  getItem: (key: string) => string|null;
  setItem: (key: string, value: string) => void;
}

const COCKPIT_TABS: readonly string[] = Object.freeze(['layers', 'shared']);
const COCKPIT_TAB_STORE = 'odea.network.cockpit_tab';
const DEFAULT_COCKPIT_STATE: CockpitState = Object.freeze({ open: false, tab: 'layers' });

function normalizeCockpitTab(tab: string|null|undefined): string {
  // includes returns false on null/undefined; cast widens the accepted type
  const id = (tab as string);
  return COCKPIT_TABS.includes(id) ? id : 'layers';
}

// Starts collapsed so 3D scene and thread composer stay unobstructed.
export function createCockpitState(storedTab: string|null = null): CockpitState {
  return { open: false, tab: normalizeCockpitTab(storedTab) };
}

export function toggleCockpit(state: CockpitState|null|undefined): CockpitState {
  const cur = state || DEFAULT_COCKPIT_STATE;
  return { open: !cur.open, tab: normalizeCockpitTab(cur.tab) };
}

export function selectCockpitTab(state: CockpitState|null|undefined, tab: string|null|undefined): CockpitState {
  return { open: true, tab: normalizeCockpitTab(tab) };
}

export function collapseCockpit(state: CockpitState|null|undefined): CockpitState {
  const cur = state || DEFAULT_COCKPIT_STATE;
  return { open: false, tab: normalizeCockpitTab(cur.tab) };
}

export function activeLayerFilterCount(layers: Record<string, unknown>|null|undefined): number {
  if (!layers || typeof layers !== 'object') return 0;
  let n = 0;
  for (const [k, def] of Object.entries(DEFAULT_NETWORK_LAYERS)) {
    if (k in layers && Boolean(layers[k]) !== def) n += 1;
  }
  return n;
}

export function cockpitHandleSummary(layers: Record<string, unknown>|null|undefined, sharedCount: number): {sharedCount: number, filteredLayers: number} {
  const count = Number.isFinite(sharedCount) ? Math.max(0, Math.floor(sharedCount)) : 0;
  return {
    sharedCount: count,
    filteredLayers: activeLayerFilterCount(layers),
  };
}

export function readCockpitTab(storage: CockpitStorage|null|undefined): string {
  try {
    return normalizeCockpitTab(storage ? storage.getItem(COCKPIT_TAB_STORE) : null);
  } catch (e) {
    return 'layers';
  }
}

export function writeCockpitTab(storage: CockpitStorage|null|undefined, tab: string|null|undefined): boolean {
  try {
    if (!storage) return false;
    storage.setItem(COCKPIT_TAB_STORE, normalizeCockpitTab(tab));
    return true;
  } catch (e) {
    return false;
  }
}
