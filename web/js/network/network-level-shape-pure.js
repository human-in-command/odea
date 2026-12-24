// @ts-check

/**
 * @typedef {{ x: number, y: number }} Point
 * @typedef {{ lobes: number, points: Point[], hollow: number }} LevelSection
 */

const SAMPLES = 360;
const RAY_STEPS = 60;

/** @type {Record<string, { lobes: number, k: number, deep: number }>} */
const SHAPES = {
  standard: { lobes: 3, k: 0.21, deep: 0.92 },
  advanced: { lobes: 4, k: 0.145, deep: 0.86 },
  expert: { lobes: 6, k: 0.12, deep: 0.82 },
  max: { lobes: 8, k: 0.078, deep: 0.82 },
};

/**
 * @param {string | null | undefined} level
 * @returns {number}
 */
export function levelSides(level) {
  return level != null && Object.hasOwn(SHAPES, level) ? SHAPES[level].lobes : 0;
}

/**
 * @param {string | null | undefined} level
 * @returns {LevelSection}
 */
export function levelSection(level) {
  const shape = level != null && Object.hasOwn(SHAPES, level) ? SHAPES[level] : null;
  if (!shape) {
    const points = [];
    for (let i = 0; i < SAMPLES; i++) {
      const a = (2 * Math.PI * i) / SAMPLES;
      points.push({ x: Math.cos(a), y: Math.sin(a) });
    }
    return { lobes: 0, points, hollow: 0 };
  }
  const { k, deep } = shape;
  const n = levelSides(level);
  const s = Math.sin(Math.PI / n) * deep;
  const r = s / (1 + s);
  const R = 1 - r;
  /** @type {Point[]} */
  const centers = [];
  for (let i = 0; i < n; i++) {
    const a = (2 * Math.PI * i) / n;
    centers.push({ x: R * Math.cos(a), y: R * Math.sin(a) });
  }
  /**
   * @param {number} x
   * @param {number} y
   */
  const field = (x, y) => {
    const d = [Math.hypot(x, y) - 0.8 * R];
    for (const c of centers) d.push(Math.hypot(x - c.x, y - c.y) - r);
    const m = Math.min(...d);
    let sum = 0;
    for (const v of d) sum += Math.exp(-(v - m) / k);
    return m - k * Math.log(sum);
  };
  /** @type {number[]} */
  const radii = [];
  for (let i = 0; i < SAMPLES; i++) {
    const a = (2 * Math.PI * i) / SAMPLES;
    const ux = Math.cos(a);
    const uy = Math.sin(a);
    let lo = 0;
    let hi = 2;
    for (let step = 0; step < RAY_STEPS; step++) {
      const mid = (lo + hi) / 2;
      if (field(mid * ux, mid * uy) < 0) lo = mid;
      else hi = mid;
    }
    radii.push((lo + hi) / 2);
  }
  const far = Math.max(...radii);
  const near = Math.min(...radii);
  const points = radii.map((rho, i) => {
    const a = (2 * Math.PI * i) / SAMPLES;
    return { x: (rho / far) * Math.cos(a), y: (rho / far) * Math.sin(a) };
  });
  return { lobes: n, points, hollow: 1 - near / far };
}
