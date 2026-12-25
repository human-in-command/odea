// @ts-check

export const SPARK_S = 1.2;
const NEWBORN_MS = 3 * 60_000;

/**
 * @typedef {{code?: string|null, handoff_codes?: string[]|null, launcher_code?: string|null,
 *   live_launcher_code?: string|null, started_at?: string}} Born
 */

/**
 * @param {Map<string, Born>} sessions
 * @returns {Map<string, string>}
 */
export function launchersOf(sessions) {
  /** @type {Map<string, string>} */ const byCode = new Map();
  for (const [id, s] of sessions) {
    for (const code of [s.code, ...(s.handoff_codes || [])]) if (code) byCode.set(code, id);
  }
  /** @type {Map<string, string>} */ const out = new Map();
  for (const [id, s] of sessions) {
    const by = byCode.get(s.launcher_code || s.live_launcher_code || '');
    if (by && by !== id) out.set(id, by);
  }
  return out;
}

/**
 * @param {string} id @param {Map<string, string>} launchers
 * @returns {[string, string][]}
 */
export function lineOf(id, launchers) {
  /** @type {[string, string][]} */ const out = [];
  const seen = new Set([id]);
  for (let at = id, by = launchers.get(at); by && !seen.has(by); at = by, by = launchers.get(at)) {
    out.push([by, at]);
    seen.add(by);
  }
  for (const [child, by] of launchers) if (by === id && !seen.has(child)) out.push([id, child]);
  return out;
}

export function newborn(/** @type {Born} */ s, /** @type {number} */ nowMs) {
  return nowMs - Date.parse(s.started_at || '') < NEWBORN_MS;
}

/**
 * @param {{x: number, y: number, z: number}} a @param {{x: number, y: number, z: number}} b
 * @param {number} over
 * @param {number} n
 */
export function inTheAir(a, b, over, n = 24) {
  const top = 2 * over - (a.y + b.y) / 2;
  return Array.from({ length: n + 1 }, (_, i) => {
    const t = i / n, u = 1 - t;
    return { x: a.x * u + b.x * t, y: a.y * u * u + 2 * top * u * t + b.y * t * t, z: a.z * u + b.z * t };
  });
}
