
import { sessionLevelInfo } from '../participants/model-pure.js';
import { liveContextMetrics } from '../sessions/warm-hibernate-pure.js';
import { cacheLifetimeMinutes, sessionSign, signFactsOf } from './network-signs-pure.js';
import { BLOCK_HEIGHT, circuitHeight } from './network-circuit-size-pure.js';
import { bandFloor, crowdedSeconds, opened, OPENING_S, retarget, settled, step } from './network-circuit-motion-pure.js';
import { CITY_PAUSE, outputRate } from './network-city-rise-pure.js';
import { pastLastCall } from './network-city-past.js';
import { G5, columnHead } from './network-g5-measures-pure.js';
import { CIRCUIT_FLASH } from './network-palette-pure.js';

const AWAY_S = 1;
const GESTURES = ['pointerdown', 'wheel', 'keydown'];

/** @param {any} g @returns {any} */
function lifeOf(g) {
  if (g.circuitLife) return g.circuitLife;
  const life = g.circuitLife = { motions: new Map(), drawn: 0, opening: /** @type {number|null} */ (0) };
  const end = () => {
    life.opening = null;
    for (const type of GESTURES) removeEventListener(type, end, true);
  };
  for (const type of GESTURES) addEventListener(type, end, true);
  return life;
}

/** @param {any} s @param {boolean} replayed @returns {number} the height of its context, hibernated or not */
const contextHeight = (s, replayed) =>
  circuitHeight(replayed && s.__then ? s.__then.tokens : liveContextMetrics(s)?.context_used, false);

/** @param {any} v @param {number|null} then the replayed instant */
function signOf(v, then) {
  const s = v.n.sess, lifetime = cacheLifetimeMinutes(s.agent_type), works = !!v.n.__lit;
  const facts = then === null ? signFactsOf(s, works) : { working: works, lastCallAt: pastLastCall(s, then) };
  const end = lifetime && facts.lastCallAt ? Date.parse(facts.lastCallAt) + lifetime * 60_000 : NaN;
  return { sign: sessionSign(facts, lifetime, then ?? Date.now()), end };
}

/** @param {any} g @param {{v: any, shaft: any}[]} columns @param {{then: number|null, still: boolean, light: boolean, V: any, unborn: {has: (id: any) => boolean}, colorOf: (v: any, shaft: any) => any}} o moves the heads too */
export function liveCircuit(g, columns, { then, still, light, V, unborn, colorOf }) {
  const life = lifeOf(g), now = performance.now() / 1000, dt = life.drawn ? now - life.drawn : 0;
  const quiet = still || then !== null || dt > AWAY_S;
  life.drawn = now;
  if (still || then !== null) life.opening = null;
  if (life.opening !== null) {
    life.opening += Math.min(dt, 0.25);
    if (life.opening > OPENING_S) life.opening = null;
  }
  const stand = columns.filter((c) => c.shaft && c.v.n.sess).map((c) => ({ ...c, ...signOf(c.v, then) }));
  const crowded = crowdedSeconds(stand.map((c) => c.end), Date.now());
  const human = [...g.hviz.values()].find((h) => !h.n.invite && !h.n.teammate && Number.isFinite(h.n.x))?.n;
  const from = (/** @type {any} */ n) => Math.hypot(n.x - (human?.x || 0), n.z - (human?.z || 0));
  const farthest = Math.max(1, ...stand.map((c) => from(c.v.n)));
  life.reach = life.opening === null ? 1e5 : life.opening / 1.9 * farthest;
  const lift = columnHead(0).ts * 0.42;
  const flash = new V.THREE.Color(light ? CIRCUIT_FLASH.light : CIRCUIT_FLASH.dark), dimmer = light ? 0.35 : 1;
  const towers = /** @type {any[]} */ ([]);
  const glows = /** @type {any[]} */ ([]);
  const motions = new Map();
  for (const { v, shaft, sign, end } of stand) {
    const s = v.n.sess, full = contextHeight(s, then !== null);
    let m = life.motions.get(v.n.id);
    if (!m || quiet) m = settled(sign, full, BLOCK_HEIGHT);
    else {
      retarget(m, sign, full, { block: BLOCK_HEIGHT, pause: CITY_PAUSE, flash: !crowded.has(Math.floor(end / 1000)) });
      step(m, dt, { rate: outputRate(g.courbes?.get(s.session_id)), block: BLOCK_HEIGHT });
    }
    motions.set(v.n.id, m);
    const born = unborn.has(v.n.id) ? 0 : life.opening === null ? 1 : opened(life.opening, from(v.n) / farthest);
    const h = m.at * born;
    v.n.y = v.n.fy = v.grp.position.y = h + lift;
    const color = colorOf(v, shaft), r = G5.columnRadius * shaft.w;
    const band = bandFloor(m, { block: BLOCK_HEIGHT, pause: CITY_PAUSE, still });
    towers.push({ x: shaft.x, z: shaft.z, r, h, color, level: sessionLevelInfo(s)?.key || 'basic', dimmed: !!v.dim,
      glass: m.glass, band, way: m.way, white: m.white, flash: m.flash, stripe: m.stripe });
    const on = (m.sign === 'working' || m.sign === 'note') && !v.dim ? born : 0;
    const whiten = Math.max(m.white, m.flash);
    const tint = whiten > 0.02 ? color.clone().lerp(flash, whiten) : color;
    const foot = (0.55 * Math.max(on, m.flash) + 0.35 * m.white) * dimmer, top = (0.2 * on + 0.5 * m.flash) * dimmer;
    if (foot > 0.004) glows.push({ x: shaft.x, y: 1.1, z: shaft.z, size: r * 2 + 16, flat: true, color: tint, opacity: foot });
    if (top > 0.004) glows.push({ x: shaft.x, y: h + 3, z: shaft.z, size: r * 1.4 + 15, flat: false, color: tint, opacity: top });
  }
  life.motions = motions;
  return { towers, glows };
}
