/*
 * Odea v2 — the user's interface, network-session-state.js:
 * what the Network scene says of a session right now: working, background job, color, state
 * (closed list: the states of `sessionState` plus `hibernated`). Stateless: reads the measured
 * activity, `graph` and the causal ignition of `tracking`.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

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
 * The Network scene reads the shared-model flag of its graph (`graph.b2Model`, set by the
 * graph module), through the scene graph's typed accessor.
 * @returns {boolean}
 */
function sharedModelOn() {
  return !!sceneGraph().b2Model;
}

/**
 * is the session working right now? The measured activity (GET /v2 activity, that of the top
 * "working" counter), not the listening state: "busy" only says it is not listening.
 * @param {SceneSession | null | undefined} s a session of the server
 * @returns {boolean}
 */
export function sessionWorks(s) {
  if (s && s.__then && replayCut() !== null) return s.__then.works;   // the city, in replay
  const a = s && s.session_id != null ? activitySession(s.session_id) : null;
  return !!a && sessionActivityState(a) === 'working';
}

/**
 * @param {SceneNode | null | undefined} n a node of the scene (`sess`, `id`)
 * @param {number} nowMs
 * @returns {boolean}
 */
export function nodeWorks(n, nowMs) {
  const srv = sessionWorks(n && n.sess);
  if (!n || replayCut() !== null) return srv;
  return workingSynced(tracking.allumage, n.id, srv, nowMs);
}

/**
 * The turn is over, but a job runs in the background (Claude Code `shell`): not work;
 * returns since when (ISO), or null.
 * @param {UiSession | null | undefined} s a session of the server
 * @returns {string|null}
 */
export function backgroundJob(s) {
  const a = s && s.session_id != null ? activitySession(s.session_id) : null;
  const act = a && a.activity;
  return act && knownState(act) === 'idle' && isBackgroundJobDetail(act.detail) ? (act.since || '') : null;
}

/**
 * @param {UiSession | null | undefined} s a session of the server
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
 * @param {SceneNode | null | undefined} n a node of the scene (`sess`, `__inOpenSharedThread`)
 * @returns {string}
 */
export function sessionSceneState(n) {
  const s = n && n.sess;
  // at work at the replayed instant: its project's color, whatever it has become since
  if (s && s.__then?.works && replayCut() !== null) return 'ecoute';
  if (s && (showsHibernatedBadge(s) || s.state === 'hibernated')) return 'hibernated';
  const st = sessionState(s);
  if (s && s.is_mine === false && sharedModelOn() && s.state !== 'ended') {
    if (n.__inOpenSharedThread || st === 'injoignable') return 'ecoute';
  }
  return st;
}

/**
 * @param {SceneNode | null | undefined} n a node of the scene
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
