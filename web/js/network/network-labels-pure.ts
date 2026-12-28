export function armedWakeup<W extends { at?: unknown }>(t: {state?: string, next_wakeup?: W|null}|null|undefined): W|null {
  const pr = t && t.next_wakeup;
  return pr && pr.at ? pr : null;
}

export const CITY_CLOSE_PX = 14;

// Hysteresis band prevents close/far label flicker at the threshold.
const CITY_FAR_PX = CITY_CLOSE_PX - 1.5;
const HEAD_FADE_MS = 200;

const ZOOM_NOTCH = 0.85;

export function zoomedIn(framed: number|undefined, distance: number) {
  return !framed || distance <= framed * ZOOM_NOTCH;
}

export const HEAD_PX = { min: 5, max: 24 };

export function headScale(radius: number, max: number = HEAD_PX.max) {
  if (radius < HEAD_PX.min) return HEAD_PX.min / radius;
  return radius > max ? max / radius : 1;
}

export function headNear(was: boolean, radius: number) {
  return radius >= (was ? CITY_FAR_PX : CITY_CLOSE_PX);
}

export function headLevel(level: number, target: number, dt: number) {
  const step = dt / HEAD_FADE_MS;
  return target > level ? Math.min(target, level + step) : Math.max(target, level - step);
}

export function cityNamed({ picked = false, thread = false, working = false, leads = false,
  talking = false, busy = false, radius = 0 } = {}) {
  if (picked) return true;
  const close = radius >= CITY_CLOSE_PX;
  return thread ? close || talking : close || (working && busy) || leads;
}

export function platesLift(plates: {g: number, d: number, h2: number, b: number}[], gap: number = 8, skip = null as boolean[]|null): number[] {
  const lifts = plates.map(() => 0);
  const placed: {g: number, d: number, h2: number, b: number}[] = [];
  for (const i of plates.map((_, k) => k).sort((a, b) => plates[b].b - plates[a].b)) {
    if (skip && skip[i]) continue;
    const r = plates[i];
    let lift = 0, over;
    while ((over = placed.find((o) => !(r.d <= o.g || r.g >= o.d || r.b - lift <= o.h2 - gap + 0.01 || r.h2 - lift >= o.b + gap - 0.01)))) {
      lift = r.b - over.h2 + gap;
    }
    lifts[i] = lift;
    placed.push({ g: r.g, d: r.d, h2: r.h2 - lift, b: r.b - lift });
  }
  return lifts;
}

export const TEAM_SPOTS = [0.5, 0.4, 0.6, 0.3, 0.7, 0.2, 0.8, 0.1, 0.9];

export const TIE_PX = 12;

export function tieOf(slot: number, height: number, radius: number = 0) {
  const side = ['down', 'left', 'right', 'up', 'left', 'right', 'down'][slot];
  const length = TIE_PX + Math.round(radius * 0.6);
  return { side, length: slot === 6 ? length + height + 2 : length };
}

export const NAME_AIR = { x: 12, y: 9 };


export function boxesMeet(a: ScreenBox, b: ScreenBox, air: {x: number, y: number} = { x: 0, y: 0 }) {
  return !(a.d + air.x < b.g || a.g - air.x > b.d || a.b + air.y < b.h2 || a.h2 - air.y > b.b);
}

export function airOf({ first, shown }: {first: boolean, shown: boolean}) {
  if (first) return { x: 0, y: 0 };
  return shown ? { x: NAME_AIR.x / 2, y: NAME_AIR.y / 2 } : NAME_AIR;
}

export function stemBox(box: ScreenBox, { side, length }: {side: string, length: number}): ScreenBox {
  const x = (box.g + box.d) / 2, y = (box.h2 + box.b) / 2;
  if (side === 'down') return { g: x, d: x, h2: box.b, b: box.b + length };
  if (side === 'up') return { g: x, d: x, h2: box.h2 - length, b: box.h2 };
  return side === 'left' ? { g: box.g - length, d: box.g, h2: y, b: y } : { g: box.d, d: box.d + length, h2: y, b: y };
}

export function towerBox(head: {x: number, y: number}, foot: {x: number, y: number}, half: number, works: boolean): ScreenBox {
  const bottom = works ? foot.y : Math.min(foot.y, head.y + half);
  return { g: Math.min(head.x, foot.x) - half, d: Math.max(head.x, foot.x) + half, h2: head.y - half, b: bottom };
}

export function shiftInside(box: {g: number, d: number, h2: number, b: number}, left: number, right: number, top: number, bottom: number) {
  return { dx: Math.max(left - box.g, 0) - Math.max(box.d - right, 0),
    dy: Math.max(top - box.h2, 0) - Math.max(box.b - bottom, 0) };
}

export type ScreenBox = { g: number; d: number; h2: number; b: number };

export function stepAside<T extends ScreenBox>(box: T, free: (q: T) => boolean): T {
  const step = box.b - box.h2 + 2;
  for (const k of [0, 1, -1, 2, -2, 3, -3]) {
    const moved = { ...box, h2: box.h2 + k * step, b: box.b + k * step };
    if (free(moved)) return moved;
  }
  const side = box.d - box.g + 4;
  for (const k of [1, -1, 2, -2]) {
    const moved = { ...box, g: box.g + k * side, d: box.d + k * side };
    if (free(moved)) return moved;
  }
  return box;
}

export function citySlot(count: number, last: number|null|undefined, rules: ((i: number) => boolean)[]) {
  for (const allowed of rules) {
    if (last != null && last >= 0 && last < count && allowed(last)) return last;
    for (let i = 0; i < count; i++) if (allowed(i)) return i;
  }
  return -1;
}

// Armed wake-ups rank above idle threads so their clock stays visible.
export function labelRankG5({ guard = false, leads = false, working = false, active = false,
  armed = false, thread = false } = {}) {
  return guard ? 0 : leads ? 0.5 : working ? 1 : active ? 2 : armed ? 3 : thread ? 4 : 5;
}

export function permanentTags(nodeList: {id: string, human?: unknown, live?: unknown, weight?: number}[], max = 25) {
  const out = new Set();
  const remainder = [];
  for (const n of nodeList) {
    if (n.human || n.live) out.add(n.id);
    else remainder.push(n);
  }
  remainder.sort((a, b) => (b.weight || 0) - (a.weight || 0)).slice(0, Math.max(0, max)).forEach((n) => out.add(n.id));
  return out;
}

export function visibleRepoName(nodeCount: number, long: boolean) {
  return !long || nodeCount >= 3;
}
