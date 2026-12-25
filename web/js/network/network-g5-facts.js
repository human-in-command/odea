
import { G5, NO_REPOSITORY } from './network-g5-pure.js';
import { graph } from './network-graph.js';
import { liveContextMetrics } from '../sessions/warm-hibernate-pure.js';
import { paletteScene, repoColor } from './network-palette.js';

// Long focal length and elevation keep front islands from occluding back ones.
export const G5_CAMERA = { fov: 18, elevation: G5.elevation, polarMin: 0.25, polarMax: 1.53 };
// Minimum label height in px keeps back-island repository names readable.
export const PLATE_MIN_PX = 20;

/**
 * @param {Parameters<typeof liveContextMetrics>[0]} s
 */
export function pctOf(s) {
  const m = liveContextMetrics(s);
  return m && m.percent != null && Number.isFinite(Number(m.percent)) ? Number(m.percent) : null;
}

/**
 * @param {{sess?: {repo?: string|null}|null}|null|undefined} n
 */
export function repoG5(n) {
  const r = n && n.sess && n.sess.repo;
  // 'aucun' is the API sentinel for sessions without a repository.
  return r && r !== 'aucun' ? r : NO_REPOSITORY;
}

export function reposTints() {
  const out = new Map();
  for (const n of graph.nodes.values()) {
    if (!n.sess) continue;
    const r = repoG5(n);
    if (!out.has(r)) out.set(r, r !== NO_REPOSITORY ? repoColor(n.sess.color_slot, n.sess.color_hex) : paletteScene().gris);
  }
  return out;
}

export const GLIDE_STEP_MS = 60;
