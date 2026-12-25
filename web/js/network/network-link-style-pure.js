// @ts-check

/**
 * Gateway guests write like agents and follow agent line styling; their badge distinguishes them.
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
