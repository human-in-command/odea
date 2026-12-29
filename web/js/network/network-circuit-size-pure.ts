export const BLOCK_TOKENS = 20_000;
export const BLOCK_HEIGHT = 7;
export const CUMULATIVE_HEIGHT = BLOCK_HEIGHT * 2;
export const FILL_SOFT_TOKENS = 1_000_000;
export const FILL_MAX_HEIGHT = BLOCK_HEIGHT * 60;
const FILL_LINEAR_HEIGHT = (FILL_SOFT_TOKENS / BLOCK_TOKENS) * BLOCK_HEIGHT;
const FILL_HEADROOM = FILL_MAX_HEIGHT - FILL_LINEAR_HEIGHT;
const FILL_SOFT_SCALE = FILL_HEADROOM / (BLOCK_HEIGHT / BLOCK_TOKENS);
const TIP_PER_WIDTH = 8;
const NARROWEST = 1.1, PER_ROOT_THREAD = 0.5, WIDEST = 3.3;

export function isCumulativeContext(
  tokens: number | null | undefined,
  nature: string | null | undefined,
): boolean {
  return nature === 'cumulative' && tokens != null && Number.isFinite(tokens) && tokens > 0;
}

export function circuitWidth(threads: number) {
  return Math.min(WIDEST, NARROWEST + PER_ROOT_THREAD * Math.sqrt(Math.max(0, threads)));
}

export function circuitRadius(threads: number) {
  return TIP_PER_WIDTH * circuitWidth(threads);
}

export function circuitHeight(
  tokens: number | null | undefined,
  hibernated: boolean,
  nature?: string | null,
) {
  if (hibernated || !tokens || !Number.isFinite(tokens) || tokens <= 0) return BLOCK_HEIGHT;
  if (nature === 'cumulative') return CUMULATIVE_HEIGHT;
  if (tokens <= FILL_SOFT_TOKENS) return Math.max(1, tokens / BLOCK_TOKENS) * BLOCK_HEIGHT;
  const excess = tokens - FILL_SOFT_TOKENS;
  return FILL_LINEAR_HEIGHT + FILL_HEADROOM * (excess / (excess + FILL_SOFT_SCALE));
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
