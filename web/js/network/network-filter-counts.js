import { filterCounts, scheduledThreads, seatedCodes } from './network-filter-pure.js';
import { filterKinds } from './network-filter.js';
import { sceneGraph } from './network-facts.js';
import { rendered } from './network-renders.js';
import { isHibernatedSession } from '../sessions/warm-hibernate-pure.js';

/** @typedef {import('../../../tests/front/types/api.generated.js').UiOverviewSession} UiSession */

/**
 * @param {boolean} replaying
 * @returns {{ kinds: Map<import('./network-facts.js').SceneNode, string[]>, counts: ReturnType<typeof filterCounts> }}
 */
export function sieveCounts(replaying) {
  const seated = seatedCodes(scheduledThreads(sceneGraph().sceneThreads));
  /** @type {Map<import('./network-facts.js').SceneNode, string[]>} */
  const kinds = new Map();
  // the forest keeps ended sessions as stems: the bar counts the living only
  const gone = (/** @type {UiSession} */ s) => !!rendered().forest && !replaying && s.state === 'ended' && !isHibernatedSession(s);
  for (const n of sceneGraph().nodes.values()) if (n.sess && !gone(n.sess)) kinds.set(n, filterKinds(n.sess, seated));
  const counts = filterCounts([...kinds.values()]);
  if (replaying) counts.working = [...kinds.keys()].filter((n) => n.sess?.__then?.works).length;
  return { kinds, counts };
}
