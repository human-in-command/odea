export const BLOCK_TOKENS = 20_000;
export const BLOCK_HEIGHT = 7;
const TIP_PER_WIDTH = 8;
const NARROWEST = 1.1, PER_ROOT_THREAD = 0.5, WIDEST = 3.3;

export function circuitWidth(threads: number) {
  return Math.min(WIDEST, NARROWEST + PER_ROOT_THREAD * Math.sqrt(Math.max(0, threads)));
}

export function circuitRadius(threads: number) {
  return TIP_PER_WIDTH * circuitWidth(threads);
}

export function circuitHeight(tokens: number|null|undefined, hibernated: boolean) {
  if (hibernated || !tokens) return BLOCK_HEIGHT;
  return Math.max(1, tokens / BLOCK_TOKENS) * BLOCK_HEIGHT;
}

export function tallestHeight(heights: number[]) {
  return heights.reduce((most, h) => Math.max(most, h), BLOCK_HEIGHT);
}


export type Point = { x: number; y: number; z: number };

export function rayToTower(from: Point, aim: Point, { x, z, r, h }: {x: number, z: number, r: number, h: number}): number|null {
  const ox = from.x - x, oz = from.z - z;
  const a = aim.x * aim.x + aim.z * aim.z, b = 2 * (ox * aim.x + oz * aim.z), c = ox * ox + oz * oz - r * r;
  const met: number[] = [];
  const inside = b * b - 4 * a * c;
  if (a > 0 && inside >= 0) {
    const t = (-b - Math.sqrt(inside)) / (2 * a), y = from.y + aim.y * t;
    if (t > 0 && y >= 0 && y <= h) met.push(t);
  }
  const roof = aim.y ? (h - from.y) / aim.y : -1;
  if (roof > 0 && Math.hypot(ox + aim.x * roof, oz + aim.z * roof) <= r) met.push(roof);
  return met.length ? Math.min(...met) : null;
}
