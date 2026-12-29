import { filterCounts, scheduledThreads, seatedCodes } from './network-filter-pure.ts';
import { filterKinds } from './network-filter.ts';
import { sceneGraph } from './network-facts.ts';
import type { SceneNode } from './network-facts.ts';

export function sieveCounts(replaying: boolean): { kinds: Map<SceneNode, string[]>; counts: ReturnType<typeof filterCounts> } {
  const seated = seatedCodes(scheduledThreads(sceneGraph().sceneThreads));
  const kinds: Map<SceneNode, string[]> = new Map();
  for (const n of sceneGraph().nodes.values()) if (n.sess) kinds.set(n, filterKinds(n.sess, seated));
  const counts = filterCounts([...kinds.values()]);
  if (replaying) counts.working = [...kinds.keys()].filter((n) => n.sess?.__then?.works).length;
  return { kinds, counts };
}
