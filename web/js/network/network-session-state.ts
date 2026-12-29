
import { activitySession } from '../activity/activity.ts';
import { agentColor, paletteScene, repoSlot } from './network-palette.ts';
import { replayCut } from './network-timeline.ts';
import { sceneGraph } from './network-facts.ts';
import { h, sessionState } from '../core/core.ts';
import { sessionBackgroundJob, sessionWorking } from '../activity/activity-pure.ts';
import { showsHibernatedBadge } from '../sessions/warm-hibernate-pure.ts';
import { tracking } from './network-tracking.ts';
import { workingSynced } from './network-pure.ts';
import type { UiOverviewSession } from '../../../tests/front/types/api.generated.js';
import type { SceneNode, SceneSession } from './network-facts.ts';

function sharedModelOn(): boolean {
  return !!sceneGraph().b2Model;
}

// Measured activity from /v2 activity rather than listening state; replay uses __then.
export function sessionWorks(s: SceneSession | null | undefined): boolean {
  if (s && s.__then && replayCut() !== null) return s.__then.works;
  const a = s && s.session_id != null ? activitySession(s.session_id) : null;
  return sessionWorking(a);
}

export function nodeWorks(n: SceneNode | null | undefined, nowMs: number): boolean {
  const srv = sessionWorks(n && n.sess);
  if (!n || replayCut() !== null) return srv;
  return workingSynced(tracking.allumage, n.id, srv, nowMs);
}

export function backgroundJob(s: UiOverviewSession | null | undefined): string | null {
  const a = s && s.session_id != null ? activitySession(s.session_id) : null;
  return sessionBackgroundJob(a) ? (a?.activity?.since || '') : null;
}

export function sessionSceneColor(s: UiOverviewSession | null | undefined): string {
  if (s && s.is_mine === false && sharedModelOn() && s.color_slot == null && !s.color_hex) {
    const P = paletteScene();
    if (P.depots && P.depots.length) {
      const seed = String(s.owner_display_name || s.agent_handle || s.code || '');
      let h = 0;
      for (let i = 0; i < seed.length; i++) h = (h * 31 + seed.charCodeAt(i)) >>> 0;
      return repoSlot(h % P.depots.length);
    }
  }
  return agentColor(s);
}

export function sessionSceneState(n: SceneNode | null | undefined): string {
  const s = n && n.sess;
  // In replay, working sessions keep their repo hue regardless of current state.
  if (s && s.__then?.works && replayCut() !== null) return 'ecoute';
  if (s && (showsHibernatedBadge(s) || s.state === 'hibernated')) return 'hibernated';
  const st = sessionState(s);
  if (s && s.is_mine === false && sharedModelOn() && s.state !== 'ended') {
    if (n.__inOpenSharedThread || st === 'injoignable') return 'ecoute';
  }
  return st;
}

export function sessionSceneWorks(n: SceneNode | null | undefined, nowMs: number): boolean {
  if (n && n.sess && n.sess.__then && replayCut() !== null) return n.sess.__then.works;
  if (n && n.sess && n.sess.is_mine === false && sharedModelOn() && n.sess.state !== 'ended' && n.__inOpenSharedThread) {
    return true;
  }
  return nodeWorks(n, nowMs);
}
