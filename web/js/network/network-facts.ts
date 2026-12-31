
import { $, h } from '../core/core.ts';
import { drawnHumanThreadCount, drawnSessionThreadCount, drawnThreadCounts } from './network-pure.ts';
import { graph } from './network-graph.ts';
import { replayCut } from './network-timeline.ts';
import { tn } from '../i18n/i18n-pure.ts';
import type { UiOverviewSession, UiOverviewThread, UiOverviewThresholds } from '../../../tests/front/types/api.generated.js';
import type { VizEntry } from './network-birth.ts';
import type { SceneNode, SceneLink } from '../../../tests/front/types/network-scene.ts';
import type { collectB2SharingModel } from '../threads/share-pure.ts';

export type { SceneNode, SceneLink };

export type IslandLayout = {
  repo: string;
  fade?: number;
  working?: number;
  n?: number;
  members?: string[];
} & Record<string, unknown>;

export type PlateIsland = {
  il: IslandLayout;
  grp: unknown;
  ground: unknown;
  built: unknown;
  opacities: unknown;
  plaque: unknown;
  onScreen?: { g: number; d: number; h2: number; b: number } | null;
  sieveFade?: number;
  w: number;
  h: number;
  perimeter?: undefined;
};

export type FloorIsland = {
  il?: null;
  grp: unknown;
  onScreen?: null;
  sieveFade?: undefined;
  plaque?: undefined;
  w?: undefined;
  h?: undefined;
  ground?: undefined;
  built?: undefined;
  opacities?: undefined;
  perimeter?: { showTeams: boolean; showOrg: boolean };
};

export type Island = PlateIsland | FloorIsland;
export type FilterBar = { update: (counts: Record<string, number>, replaying: boolean) => void };
export type ReadWindow = Record<string, unknown> | null;
export type ReadSession = Record<string, unknown>;
export type SceneSession = UiOverviewSession & { __then?: { works: boolean; unborn?: boolean }; __inOpenSharedThread?: boolean };

export interface SceneGraph {
  nodes: Map<string, SceneNode>;
  links: Map<string, SceneLink>;
  epingles: Set<string>;
  mobiles: Set<string>;
  nouveaux: Set<string>;
  idsConnus: Set<string> | null;
  lkeysConnus: Set<string>;
  nouveauxT1: number | undefined;
  nouveauxT2: number | undefined;
  userMoved: boolean | undefined;
  dragging: boolean | undefined;
  deferFrame?: import('./network-g5-defer-pure.ts').DeferFrame;
  deferReset?: boolean;
  sceneThreads: UiOverviewThread[] | null;
  thr: Partial<UiOverviewThresholds> | undefined;
  hoverNode: SceneNode | null;
  hlNode?: SceneNode | null;
  hoverRepo?: string | null;
  visibleProjects?: number;
  lastEllipses?: Array<{ repo: string; cx: number; cy: number; rx: number; ry: number }>;
  invites?: Array<{ handle: string; active?: boolean; thread_id?: number }>;
  labels: Map<string, HTMLElement>;
  labelLayer: HTMLElement;
  sessionsEtiquetees: UiOverviewSession[] | undefined;
  updating: boolean | undefined;
  b2Model: ReturnType<typeof collectB2SharingModel> | null | undefined;
  b2OrgEl: HTMLElement | null | undefined;
  b2Badges: Array<{ sprite: unknown; w: number; h: number }>;
  regleG5: { grp: unknown; els: unknown[]; x: number; z: number } | null | undefined;
  iles: Array<Island>;
  g5: unknown;
  aviz: Map<string, VizEntry & Record<string, unknown>>;
  hviz: Map<string, VizEntry & Record<string, unknown>>;
  tviz: Map<string, VizEntry & Record<string, unknown>>;
  filterBar: FilterBar;
  G: unknown;
  V: unknown;
  host: HTMLElement | null | undefined;
}

// Cast through unknown because network-graph.ts initializes runtime fields lazily.
export function sceneGraph(): SceneGraph { return graph as unknown as SceneGraph; }

let linked: { threads: UiOverviewThread[] | null; isReplay: boolean; counts: Map<string, number> } = {
  threads: null, isReplay: false, counts: new Map(),
};

export function sessionDrawnThreads(s: UiOverviewSession): number {
  const threads = sceneGraph().sceneThreads, isReplay = replayCut() !== null;
  if (!threads || !s?.code) return drawnSessionThreadCount(s, threads, isReplay);
  // Overview poll produces a fresh threads array each time.
  if (linked.threads !== threads || linked.isReplay !== isReplay) linked = { threads, isReplay, counts: drawnThreadCounts(threads, isReplay) };
  return linked.counts.get(s.code) || 0;
}

export function humanDrawnThreads(x: { handle?: string; threads?: Array<{ thread_id?: number; member?: boolean }> | null }): number {
  return drawnHumanThreadCount(x, sceneGraph().sceneThreads, replayCut() !== null);
}

// Chain key keeps handoff successors on the same node without popping.
export function sessKey(s: Pick<UiOverviewSession, 'agent_handle' | 'chain' | 'code' | 'session_id'>): string {
  return `s:${s.agent_handle}#${s.chain || s.code || s.session_id}`;
}

// Include |clos when guest access is revoked so Three.js rebuilds the node dimmed.
export function humKey(x: { handle: string; invite?: boolean }): string {
  const inv = x && x.invite ? (sceneGraph().invites || []).find((i) => i.handle === x.handle) : null;
  return `h:${x.handle}${inv && !inv.active ? '|clos' : ''}`;
}

export function relayedText(s: Pick<UiOverviewSession, 'handed_off'>): string {
  const n = s.handed_off || 0;
  return n ? tn('net.relayed_times', n) : '';
}

export function recentMin(): number {
  const thr = sceneGraph().thr || {};
  return thr.recent_min != null ? thr.recent_min : 10;
}
