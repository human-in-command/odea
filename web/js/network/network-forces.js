/*
 * Odea v2 — the user's interface, network-forces.js:
 * which line of the Network view is a human or an agent thread. Stateless.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { threadLineKind } from './network-pure.js';

/** @typedef {import('./network-facts.js').SceneLink} SceneLink */

/**
 * A line from a human (not a guest) to a thread: thin, in their colour (`threadLineKind`).
 * @param {SceneLink} l
 */
export function humanThread(l) {
  return threadLineKind(l.source, l.target) === 'human';
}

/**
 * A line from a session or a guest to a thread (`threadLineKind`).
 * @param {SceneLink} l
 */
export function agentThread(l) {
  return threadLineKind(l.source, l.target) === 'agent';
}
