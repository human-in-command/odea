export function threadLineKind(a: unknown, b: unknown): 'human' | 'agent' | null {
  if (!a || !b || typeof a !== 'object' || typeof b !== 'object') return null;
  const nodeA = (a as { fil?: unknown, humain?: unknown, invite?: unknown });
  const nodeB = (b as { fil?: unknown, humain?: unknown, invite?: unknown });
  const thread = nodeA.fil ? nodeA : nodeB.fil ? nodeB : null;
  const other = thread === nodeA ? nodeB : nodeA;
  if (!thread || other.fil) return null;
  return other.humain && !other.invite ? 'human' : 'agent';
}
