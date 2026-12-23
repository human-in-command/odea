/*
 * Odea — network-scene.d.ts: the nodes of the Network scene (web/js/network/), for the
 * zero-bundler JSDoc typecheck. Types live here, outside web/, shared by its modules.
 */

import type {
  UiOverviewGuest, UiOverviewHuman, UiOverviewSession, UiOverviewTeamRef, UiOverviewThread,
} from './api.generated.js';
import type { humanPresenceLine } from '../../../web/js/participants/human-presence-pure.js';

/**
 * The session of a node: the served one, completed by the view (an aggregated "N ended" ball,
 * its replayed state).
 */
export type NodeSession = UiOverviewSession & { agrege?: { n: number }; __then?: { works: boolean } };

/** The human of a node: a period human, a gateway guest or a teammate. */
export type NodeHuman = UiOverviewHuman & Partial<UiOverviewGuest> & { invite?: boolean };

/** A node of the scene: a session, a thread or a human. */
export interface SceneNode {
  id: string;
  x?: number;
  y?: number;
  z?: number;
  sess?: NodeSession;
  fil?: UiOverviewThread;
  humain?: NodeHuman;
  invite?: boolean;
  teammate?: boolean;
  teams?: UiOverviewTeamRef[];
  presence?: Parameters<typeof humanPresenceLine>[0];
  last_message_at?: string | null;
  last_message_since_s?: number | null;
  __rank?: number;
  /** Leads its whole project; worked most of the last hour. */
  __head?: boolean;
  __busy?: boolean;
  __absent?: boolean;
}

/** A line of the scene. `any`: the material of the vendored 3D bundle has no types. */
export interface SceneLink {
  source: SceneNode;
  target: SceneNode;
  __tid?: number;
  membre?: boolean;
  msgs?: number;
  recents?: number;
  __lineObj?: { material: any };
}
