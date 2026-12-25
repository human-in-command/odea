// @ts-check
/*
 * Odea v2 — network-link-style-pure.js: the kind of a participant line: from a human, or from an agent.
 *
 * Pure logic: neither DOM nor network.
 */

/**
 * The kind of a line between two scene nodes, for its style: `'human'` from a human to a
 * thread (a thin line in their colour, no halo), `'agent'` from any other participant to a
 * thread — a session, and a guest too: a code gateway guest writes in its thread like an
 * agent, its line follows the same activity rule; its status shows by its "INVITÉ" badge,
 * not by a weaker line — else null (not a participant line).
 * @param {unknown} a
 * @param {unknown} b
 * @returns {'human' | 'agent' | null}
 */
export function threadLineKind(a, b) {
  if (!a || !b || typeof a !== 'object' || typeof b !== 'object') return null;
  const nodeA = /** @type {{ fil?: unknown, humain?: unknown, invite?: unknown }} */ (a);
  const nodeB = /** @type {{ fil?: unknown, humain?: unknown, invite?: unknown }} */ (b);
  const thread = nodeA.fil ? nodeA : nodeB.fil ? nodeB : null;
  const other = thread === nodeA ? nodeB : nodeA;
  if (!thread || other.fil) return null;
  return other.humain && !other.invite ? 'human' : 'agent';
}
