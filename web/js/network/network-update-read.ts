
import { activeLayers } from './network-links.ts';
import { longPeriod, replaySlice, sizeScale } from './network-pure.ts';
import { collectB2SharingModel, nodeVisibleUnderLayers } from '../threads/share-pure.ts';
import { getWindowHours, keepPlaces, sceneWindow, threadLiveliness } from './network-view-state.ts';
import { replayCut, setCityTexts, temperature } from './network-timeline.ts';
import { markThen } from './network-city-places-pure.ts';
import { graph } from './network-graph.ts';
import { humKey, sessKey } from './network-facts.ts';
import { humanThreadIdsByUser } from '../participants/human-presence-pure.ts';
import { rendered } from './network-renders.ts';
import { updateCaption } from './network-caption.ts';
import type { UiOverviewGuest, UiOverviewHuman, UiOverviewSession, UiOverviewThread, UiUserPresence } from '../../../tests/front/types/api.generated.js';
import type { NetworkLayers, NetworkOverview } from './network-view-state.ts';
import type { RebuildState } from './network-scene-state-pure.ts';
import type { SceneGraph } from './network-facts.ts';
import type { SceneNode } from '../../../tests/front/types/network-scene.ts';

// Local typedef avoids a strict-check cycle with network-update-nodes.ts.
export interface TellingLike {
  handle: string;
  name?: string;
  display_name?: string;
  invite?: boolean;
  teammate?: boolean;
}

export interface TeammatesRead {
  teammates: Array<{
    handle: string;
    name?: string;
    display_name?: string;
    has_machine?: boolean;
    teammate?: boolean;
    standalone?: boolean;
    teams?: unknown;
    presence?: UiUserPresence | null;
    last_message_at?: string | null;
    last_message_since_s?: number | null;
    user_id?: number | null;
    teamThreadIds?: number[];
    messages?: number;
    threads?: Array<{ thread_id?: number; member?: boolean; messages?: number; series?: number[] | null }> | null;
  }>;
  b2Model: unknown;
  teammateTeamsByHandle: Map<string, unknown>;
  teammateThreadsByHandle: Map<string, Set<number>>;
  teammateHasMachineByHandle: Map<string, boolean>;
  teammatePeerNameByHandle: Map<string, string>;
  teammatePresenceByHandle: Map<string, unknown>;
  teammateLastMessageByHandle: Map<string, { at: string | null; sinceS: number | null }>;
}

export interface RebuildG {
  scene(): { add(o: unknown): void; remove(o: unknown): void };
  graphData(data?: { nodes: unknown[]; links: unknown[] }): { nodes: SceneNode[]; links: unknown[] };
  pauseAnimation(): void;
  resumeAnimation(): void;
}

export type RebuildGraph = Omit<SceneGraph, 'G' | 'aviz' | 'hviz' | 'tviz'> & {
  ok: boolean | null;
  decision: RebuildState;
  differe: boolean;
  dernierOv: NetworkOverview | null;
  rawOv: NetworkOverview | null | undefined;
  periodH: number | undefined;
  contextMode: string | undefined;
  shownLayers: string | undefined;
  layersChanged: boolean | undefined;
  nmax: number;
  longue: boolean;
  permanentes: Set<string> | null;
  humains: Array<UiOverviewHuman & { teamThreadIds?: number[] }>;
  hlNode: SceneNode | null | undefined;
  absents: number;
  framed: boolean | undefined;
  fitT: number | undefined;
  cadrageProvisoire: boolean | undefined;
  donneesNeuves: boolean | undefined;
  sig: string | undefined;
  decayT: number | undefined;
  stepFrom: NetworkOverview | null | undefined;
  stepTurn: number | undefined;
  g5Memory: unknown;
  ilesSig: unknown;
  ilesStyle: unknown;
  G: RebuildG;
  aviz: Map<string, { grp: Parameters<typeof import('./network-birth.ts').fadeInPlace>[1]; base?: number } & Record<string, unknown>>;
  hviz: Map<string, { base?: number } & Record<string, unknown>>;
  tviz: Map<string, { base?: number } & Record<string, unknown>>;
};

const g = graph as unknown as RebuildGraph;

export interface ContextNote {
  contextChanged: boolean;
  resetLayout: boolean;
  applyReset: boolean;
}

export interface OverviewRead {
  ov: NetworkOverview;
  w: Record<string, unknown> | null | undefined;
  layers: NetworkLayers | null;
  sessions: UiOverviewSession[];
  threadList: Array<UiOverviewThread & { partage?: UiOverviewThread['sharing']; __temp?: number; __viv?: number }>;
  humans: Array<UiOverviewHuman & { teamThreadIds?: number[] }>;
  guests: Array<UiOverviewGuest & { invite: boolean }>;
  cut?: number | null;
  isReplay?: boolean;
  b2Model?: unknown;
}

// Key overview filter mode per response object so intermediate replays never consume a mode switch.
const overviewModes = new WeakMap<object, string>();

export function noteOverviewMode(ov: NetworkOverview | null | undefined, mode: string) {
  if (ov && typeof ov === 'object') overviewModes.set(ov, mode);
}

export function noteContext(rawOv: NetworkOverview | null | undefined): ContextNote {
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

export function readOverview(rawOv: NetworkOverview): OverviewRead {
  g.rawOv = rawOv;
  const ov = rawOv;
  keepPlaces(!!rendered().city);
  const w = sceneWindow(ov.window) as unknown as Record<string, unknown> | null | undefined;
  const slice = replaySlice(ov.window, replayCut(), Date.now());
  markThen((w && w.sessions as UiOverviewSession[]) || [], rendered().city && slice ? slice.finMs : null, Date.now());
  setCityTexts(!!rendered().city);
  const layers = activeLayers(ov);
  const sessions: UiOverviewSession[] = [];
  const shadeOf = ov.shades || {};
  for (const s of (w && w.sessions as UiOverviewSession[]) || []) {
    (s as UiOverviewSession & { shade?: number }).shade = shadeOf[s.code];
    if (!layers || nodeVisibleUnderLayers({ sess: s }, layers)) sessions.push(s);
  }
  const threadList: OverviewRead['threadList'] = [];
  for (const t of (w && w.threads as UiOverviewThread[]) || []) {
    if (!layers || nodeVisibleUnderLayers({ fil: t }, layers)) threadList.push(t);
  }
  g.sceneThreads = threadList;
  const humans = (w && w.humans as Array<UiOverviewHuman & { teamThreadIds?: number[] }>) || [];
  g.humains = humans;
  // Keep guests out of graph.humains so they never trigger human-at-center rules.
  const guests: Array<UiOverviewGuest & { invite: boolean }> = ((w && w.guests as UiOverviewGuest[]) || []).map((x) => ({ ...x, invite: true }));
  g.invites = guests;
  return { ov, w, layers, sessions, threadList, humans, guests } as unknown as OverviewRead;
}

export function collectTeammates(R: OverviewRead): TeammatesRead {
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
    threadList as unknown as Parameters<typeof humanThreadIdsByUser>[0]);
  if (b2Model && layers) {
    const humanByName = new Map();
    const firstToken = (raw: unknown) => String(raw || '').trim().toLowerCase().split(/[\s@]+/)[0] || '';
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

export function scaleAndTags(R: OverviewRead, telling: TellingLike[]) {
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
