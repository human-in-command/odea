
import type {
  UiOverviewGuest, UiOverviewHuman, UiOverviewSession, UiOverviewTeamRef, UiOverviewThread,
} from './api.generated.js';
import type { humanPresenceLine } from '../../../web/js/participants/human-presence-pure.js';

// Served session augmented with aggregated "N ended" count and replayed state.
export type NodeSession = UiOverviewSession & { agrege?: { n: number }; __then?: { works: boolean } };

export type NodeHuman = UiOverviewHuman & Partial<UiOverviewGuest> & { invite?: boolean };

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

export interface SceneLink {
  source: SceneNode;
  target: SceneNode;
  __tid?: number;
  membre?: boolean;
  msgs?: number;
  recents?: number;
}
