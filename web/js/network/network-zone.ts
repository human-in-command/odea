
import { graph } from './network-graph.ts';
import { zoneMargins } from './network-pure.ts';
import type { SceneGraph } from './network-style-3d.ts';

const SCENE_BARS = '.graph-tools, #view-reseau .ov-bar, #view-reseau .ov-rampe, #ov-stats, #ov-frise';

const view = graph as unknown as SceneGraph;

export function usefulZone(wL: number, earlyH: number) {
  if (!view.host) return { haut: 0, bas: 0 };
  const hr = view.host.getBoundingClientRect();
  const rectList = [];
  for (const el of document.querySelectorAll(SCENE_BARS) as NodeListOf<HTMLElement>) {
    if (el.hidden) continue;
    const q = el.getBoundingClientRect();
    rectList.push({ x0: q.left - hr.left, y0: q.top - hr.top, x1: q.right - hr.left, y1: q.bottom - hr.top });
  }
  return zoneMargins(rectList, wL, earlyH);
}

// Cache zone margins for 500 ms so the frame loop avoids per-frame DOM reflow.
export function currentZone(wL: number, earlyH: number) {
  const t = performance.now();
  if (!view.zone || t - view.zone.t > 500) view.zone = { t, ...usefulZone(wL, earlyH) };
  return view.zone;
}
