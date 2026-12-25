
import { graph } from './network-graph.js';
import { zoneMargins } from './network-pure.js';

const SCENE_BARS = '.graph-tools, #view-reseau .ov-bar, #view-reseau .ov-rampe, #ov-stats, #ov-frise';

const view = /** @type {import('./network-style-3d.js').SceneGraph} */ (/** @type {unknown} */ (graph));

/**
 * @param {number} wL @param {number} earlyH
 */
export function usefulZone(wL, earlyH) {
  if (!view.host) return { haut: 0, bas: 0 };
  const hr = view.host.getBoundingClientRect();
  const rectList = [];
  for (const el of /** @type {NodeListOf<HTMLElement>} */ (document.querySelectorAll(SCENE_BARS))) {
    if (el.hidden) continue;
    const q = el.getBoundingClientRect();
    rectList.push({ x0: q.left - hr.left, y0: q.top - hr.top, x1: q.right - hr.left, y1: q.bottom - hr.top });
  }
  return zoneMargins(rectList, wL, earlyH);
}

// Cache zone margins for 500 ms so the frame loop avoids per-frame DOM reflow.
/**
 * @param {number} wL @param {number} earlyH
 */
export function currentZone(wL, earlyH) {
  const t = performance.now();
  if (!view.zone || t - view.zone.t > 500) view.zone = { t, ...usefulZone(wL, earlyH) };
  return view.zone;
}
