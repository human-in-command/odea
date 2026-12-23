/*
 * Odea v2 — the user's interface, network-facts.js:
 * small facts the Network view reads from its sessions and humans: the key of a node, the
 * threads drawn around it, the handoff trace, the "recent" window. Stateless: reads
 * `graph`, owns nothing.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { $, h } from '../core/core.js';
import { drawnHumanThreadCount, drawnSessionThreadCount } from './network-pure.js';
import { graph } from './network-graph.js';
import { replayCut } from './network-timeline.js';
import { tn } from '../i18n/i18n-pure.js';

/**
 * The scene graph of network-graph.js, read as the open record it is: other modules set some
 * of its fields at runtime, so the record is not spelled out here.
 * @returns {any}
 */
function sceneGraph() { return graph; }

/**
 * Drawn threads currently linked to session `s` in the active scene.
 * @param {any} s a session of the scene
 * @returns {any} the count (number); open so that the tooltip's optional `drawnThreads`
 *   parameter, typed in network-curve-pure.js, accepts it
 */
export function sessionDrawnThreads(s) {
  return drawnSessionThreadCount(s, sceneGraph().sceneThreads, replayCut() !== null);
}

/**
 * Threads currently linked to human `x` in the active scene.
 * @param {any} x a human of the scene
 * @returns {number}
 */
export function humanDrawnThreads(x) {
  return drawnHumanThreadCount(x, sceneGraph().sceneThreads, replayCut() !== null);
}

/**
 * The key of a session node: the handle keeps the visual identity (agent color), the session
 * code distinguishes the ball; fallback without code: the number, always present. A handoff
 * chain keeps the code of its first session (`chain`): the successor takes over the node,
 * its place and lines, without a node "popping".
 * @param {any} s
 * @returns {string}
 */
export function sessKey(s) { return `s:${s.agent_handle}#${s.chain || s.code || s.session_id}`; }

/**
 * The key of a human node: the handle alone: a human has neither session nor code, and the
 * handle name@machine is unambiguous.
 */
/**
 * The key of a human or guest. That of a guest changes with the state of their access: the
 * three node is built once, in its colors; a revocation must redo it (pale) without
 * reloading the page.
 * @param {any} x a human or a guest
 * @returns {string}
 */
export function humKey(x) {
  const inv = x && x.invite ? (sceneGraph().invites || []).find((/** @type {any} */ i) => i.handle === x.handle) : null;
  return `h:${x.handle}${inv && !inv.active ? '|clos' : ''}`;
}

/**
 * "handed off 2 times": the trace of a handoff chain.
 * @param {any} s
 * @returns {string}
 */
export function relayedText(s) {
  const n = s.handed_off || 0;
  return n ? tn('net.relayed_times', n) : '';
}

/**
 * The window of the `recents` counters (minutes), server threshold.
 * @returns {number}
 */
export function recentMin() {
  const thr = sceneGraph().thr || {};
  return thr.recent_min != null ? thr.recent_min : 10;
}
