
import { sessionKeys } from '../sessions/session-relays-pure.ts';
import { now } from '../core/core.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { DEFAULT_NETWORK_LAYERS } from '../threads/share-pure.ts';
import { sessionWorking } from '../activity/activity-pure.ts';
import { activitySession, workingOnes } from '../activity/activity.ts';
import {
  shrinkWindow, withoutClosedThreads, withoutTerminated, replaySlice,
} from './network-pure.ts';
import { computeThreadLiveliness, replayCut } from './network-timeline.ts';
import { graph } from './network-graph.ts';
import type { SceneWindow, Slice } from './network-ended-pure.ts';
import type { UiOverviewResponse, UiOverviewSession, UiOverviewTeam, UiOverviewThread, UiOverviewWindow } from '../../../tests/front/types/api.generated.js';

export type NetworkLayers = { projects: boolean; teams: boolean; organization: boolean; sharedOnly: boolean };
export type NetworkOverview = Omit<UiOverviewResponse, 'teams'> & {
  teams?: Array<UiOverviewTeam & { organization_name?: string }> | null;
};

let dataClean: { ov: NetworkOverview } | null = null;

export function filteredOverview(): NetworkOverview | null {
  return dataClean ? dataClean.ov : null;
}

export function filteredWindow(): UiOverviewWindow | null | undefined {
  const ov = filteredOverview();
  return ov ? ov.window : null;
}

export function setOverviewData(ov: NetworkOverview | null) {
  dataClean = ov ? { ov } : null;
}

export const WINDOW_HS = [24];
export const WINDOW_LABEL: Record<number, string> = {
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
} catch (e) {}

export function getWindowHours(): number {
  return windowCleanH;
}

export function setWindowHours(hours: number) {
  if (hours === windowCleanH) return false;
  windowCleanH = hours;
  try { localStorage.setItem(WINDOW_STORE, String(hours)); } catch (e) {}
  return true;
}

export function periodLabel(): string {
  return WINDOW_LABEL[windowCleanH] || '24 h';
}

const LAYERS_STORE = 'odea.network.layers';
let networkLayers: NetworkLayers = { ...DEFAULT_NETWORK_LAYERS };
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
} catch (e) {}

export function getNetworkLayers(): NetworkLayers {
  return { ...networkLayers };
}

export function setNetworkLayerState(key: string, value: boolean): boolean {
  if (!(key in DEFAULT_NETWORK_LAYERS)) return false;
  networkLayers = { ...networkLayers, [key]: Boolean(value) };
  try { localStorage.setItem(LAYERS_STORE, JSON.stringify(networkLayers)); } catch (e) {}
  return true;
}

let sceneSrc: UiOverviewWindow | null | undefined = null;
let cutScene: number | null = null;
let workScene = '';
let sceneOut: UiOverviewWindow | null | undefined = null;

let placesKept = false;
let endedKept = false;

export function keepPlaces(kept: boolean, ended = false) {
  placesKept = kept;
  endedKept = ended;
}

const upToNow = (start: Slice) => ({ debutMs: start.debutMs, finMs: now() });

export function sceneWindow(w: UiOverviewWindow | null | undefined): UiOverviewWindow | null | undefined {
  const activeOnes = workingOnes();
  const inWork = new Set(
    ((w && w.sessions) || [])
      .filter((s) => {
        if (s.session_id == null) return false;
        if (activeOnes) return activeOnes.has(s.session_id);
        const a = activitySession(s.session_id);
        return a ? sessionWorking(a) : Boolean(s.in_turn);
      })
      .flatMap(sessionKeys),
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
    // Sessions kept as working remain visible regardless of thread state.
    const staying = endedKept ? new Set(((w && w.sessions) || []).flatMap(sessionKeys)) : inWork;
    sceneOut = w ? shrinkWindow(withoutClosedThreads(withoutTerminated(w, present), staying, slice)) : w;
  }
  return sceneOut;
}

// Seat every period session across views so switching view never shifts seats.
export function periodSessions(w: SceneWindow | null | undefined): UiOverviewSession[] {
  if (!w) return [];
  const slice = replaySlice(w, replayCut(), now());
  const start = replaySlice(w, 0, now());
  const present = start ? upToNow(start) : slice;
  const all = new Set((w.sessions || []).flatMap(sessionKeys));
  return shrinkWindow(withoutClosedThreads(withoutTerminated(w, present), all, slice))?.sessions || [];
}

export function threadLiveliness(t: Partial<UiOverviewThread>, w: SceneWindow | null | undefined = filteredWindow()): number {
  return computeThreadLiveliness(t, w, graph.thr);
}
