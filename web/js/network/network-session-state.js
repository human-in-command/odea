
import { activitySession } from '../activity/activity.js';
import { agentColor, paletteScene, repoSlot } from './network-palette.js';
import { replayCut } from './network-timeline.js';
import { sceneGraph } from './network-facts.js';
import { h, sessionState } from '../core/core.js';
import { isBackgroundJobDetail, knownState, sessionActivityState } from '../activity/activity-pure.js';
import { showsHibernatedBadge } from '../sessions/warm-hibernate-pure.js';
import { tracking } from './network-tracking.js';
import { workingSynced } from './network-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} UiSession */
/** @typedef {import('./network-facts.js').SceneNode} SceneNode */
/** @typedef {import('./network-facts.js').SceneSession} SceneSession */

/**
 * @returns {boolean}
 */
function sharedModelOn() {
  return !!sceneGraph().b2Model;
}

/**
 * Measured activity from /v2 activity rather than listening state; replay uses __then.
 * @param {SceneSession | null | undefined} s
 * @returns {boolean}
 */
export function sessionWorks(s) {
  if (s && s.__then && replayCut() !== null) return s.__then.works;
  const a = s && s.session_id != null ? activitySession(s.session_id) : null;
  return !!a && sessionActivityState(a) === 'working';
}

/**
 * @param {SceneNode | null | undefined} n
 * @param {number} nowMs
 * @returns {boolean}
 */
export function nodeWorks(n, nowMs) {
  const srv = sessionWorks(n && n.sess);
  if (!n || replayCut() !== null) return srv;
  return workingSynced(tracking.allumage, n.id, srv, nowMs);
}

/**
 * @param {UiSession | null | undefined} s
 * @returns {string|null}
 */
export function backgroundJob(s) {
  const a = s && s.session_id != null ? activitySession(s.session_id) : null;
  const act = a && a.activity;
  return act && knownState(act) === 'idle' && isBackgroundJobDetail(act.detail) ? (act.since || '') : null;
}

/**
 * @param {UiSession | null | undefined} s
 * @returns {string}
 */
export function sessionSceneColor(s) {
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

/**
 * @param {SceneNode | null | undefined} n
 * @returns {string}
 */
export function sessionSceneState(n) {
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

/**
 * @param {SceneNode | null | undefined} n
 * @param {number} nowMs
 * @returns {boolean}
 */
export function sessionSceneWorks(n, nowMs) {
  if (n && n.sess && n.sess.__then && replayCut() !== null) return n.sess.__then.works;
  if (n && n.sess && n.sess.is_mine === false && sharedModelOn() && n.sess.state !== 'ended' && n.__inOpenSharedThread) {
    return true;
  }
  return nodeWorks(n, nowMs);
}
