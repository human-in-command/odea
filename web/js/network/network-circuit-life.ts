
import { sessionLevelInfo } from '../participants/model-pure.ts';
import { liveContextMetrics } from '../sessions/warm-hibernate-pure.ts';
import { cacheLifetimeMinutes, sessionSign, signFactsOf } from './network-signs-pure.ts';
import { BLOCK_HEIGHT, circuitHeight, isCumulativeContext } from './network-circuit-size-pure.ts';
import { advanceOpening, bandFloor, bandPulse, crowdedSeconds, opened, retarget, settled, step } from './network-circuit-motion-pure.ts';
import { backgroundJob } from './network-session-state.ts';
import { theHuman } from './network-city-rings.ts';
import { CITY_PAUSE, outputRate } from './network-city-rise-pure.ts';
import { pastLastCall } from './network-city-past.ts';
import { G5, columnHead } from './network-g5-measures-pure.ts';
import { CIRCUIT_FLASH } from './network-palette-pure.ts';

import type { Motion } from './network-circuit-motion-pure.ts';

const AWAY_S = 1;
const GESTURES = ['pointerdown', 'wheel', 'keydown'];

interface LifeState {
  motions: Map<string, Motion>;
  drawn: number;
  opening: number | null;
  reach?: number;
}
interface LifeSession {
  session_id: number;
  agent_type?: string;
  metrics?: { context_used?: number | null; nature?: string | null } | null;
  __then?: { tokens?: number | null };
}
interface LifeNode {
  id: string;
  x: number;
  y?: number;
  fy?: number;
  z: number;
  __lit?: boolean;
  sess: LifeSession;
}
interface LifeVisual {
  n: LifeNode;
  dim?: boolean;
  grp: { position: { y: number } };
}
interface LifeShaft {
  x: number;
  z: number;
  w: number;
}
interface LifeColor {
  clone(): LifeColor;
  lerp(c: LifeColor, t: number): LifeColor;
}
interface LifeGraph {
  circuitLife?: LifeState;
  courbes?: Map<number, number[]>;
}

function lifeOf(g: LifeGraph): LifeState {
  if (g.circuitLife) return g.circuitLife;
  const life: LifeState = g.circuitLife = { motions: new Map(), drawn: 0, opening: 0 };
  const end = () => {
    life.opening = null;
    for (const type of GESTURES) removeEventListener(type, end, true);
  };
  for (const type of GESTURES) addEventListener(type, end, true);
  return life;
}

const contextReading = (s: LifeSession, replayed: boolean) => {
  if (replayed && s.__then) return { tokens: s.__then.tokens, nature: s.metrics?.nature };
  const cm = liveContextMetrics(s as unknown as Parameters<typeof liveContextMetrics>[0]);
  return { tokens: cm?.context_used, nature: cm?.nature };
};

function signOf(v: { n: LifeNode }, then: number | null) {
  const s = v.n.sess, lifetime = cacheLifetimeMinutes(s as unknown as Parameters<typeof cacheLifetimeMinutes>[0]), works = !!v.n.__lit;
  const jobSince = then === null ? backgroundJob(s as unknown as Parameters<typeof backgroundJob>[0]) : null;
  const facts = then === null
    ? signFactsOf(s as unknown as Parameters<typeof signFactsOf>[0], works, jobSince !== null)
    : { working: works, lastCallAt: pastLastCall(s as unknown as Parameters<typeof pastLastCall>[0], then) };
  const end = lifetime && facts.lastCallAt ? Date.parse(facts.lastCallAt) + lifetime * 60_000 : NaN;
  return { sign: sessionSign(facts, lifetime, then ?? Date.now()), end, jobSince };
}

export function liveCircuit(
  g: LifeGraph,
  columns: { v: LifeVisual; shaft: LifeShaft | null | undefined }[],
  { then, still, light, V, unborn, colorOf }: {
    then: number | null;
    still: boolean;
    light: boolean;
    V: { THREE: { Color: new (c: unknown) => LifeColor } };
    unborn: { has: (id: string) => boolean };
    colorOf: (v: LifeVisual, shaft: LifeShaft) => LifeColor;
  },
) {
  const life = lifeOf(g), now = performance.now() / 1000, dt = life.drawn ? now - life.drawn : 0;
  const quiet = still || then !== null || dt > AWAY_S;
  life.drawn = now;
  life.opening = still || then !== null ? null : advanceOpening(life.opening, dt);
  const stand = (columns.filter((c) => c.shaft && c.v.n.sess) as Array<{ v: LifeVisual; shaft: LifeShaft }>).map((c) => ({ ...c, ...signOf(c.v, then) }));
  const crowded = crowdedSeconds(stand.map((c) => c.end), Date.now());
  const me = theHuman(), human = me && Number.isFinite(me.x) ? me : null;
  const from = (n: LifeNode) => Math.hypot(n.x - (human?.x || 0), n.z - (human?.z || 0));
  const farthest = Math.max(1, ...stand.map((c) => from(c.v.n)));
  life.reach = life.opening === null ? 1e5 : life.opening / 1.9 * farthest;
  const lift = columnHead(0).ts * 0.42;
  const flash = new V.THREE.Color(light ? CIRCUIT_FLASH.light : CIRCUIT_FLASH.dark), dimmer = light ? 0.35 : 1;
  const towers: Array<{ x: number; z: number; r: number; h: number; color: LifeColor; level: string; dimmed: boolean; glass: boolean; cumulative: boolean; band: number; way: number; work: boolean; bandAlpha: number; white: number; flash: number }> = [];
  const glows: Array<{ x: number; y: number; z: number; size: number; flat: boolean; color: LifeColor; opacity: number }> = [];
  const motions = new Map<string, Motion>();
  for (const { v, shaft, sign, end, jobSince } of stand) {
    const s = v.n.sess, reading = contextReading(s, then !== null);
    const full = circuitHeight(reading.tokens, false, reading.nature);
    const cumulative = sign !== 'hibernated' && isCumulativeContext(reading.tokens, reading.nature);
    let m = life.motions.get(v.n.id);
    if (!m || quiet) m = settled(sign, full, BLOCK_HEIGHT, jobSince);
    else {
      retarget(m, sign, full, { block: BLOCK_HEIGHT, pause: CITY_PAUSE, flash: !crowded.has(Math.floor(end / 1000)), stoppedAt: jobSince });
      step(m, dt, { rate: outputRate(g.courbes?.get(s.session_id)), block: BLOCK_HEIGHT });
    }
    motions.set(v.n.id, m);
    const born = unborn.has(v.n.id) ? 0 : life.opening === null ? 1 : opened(life.opening, from(v.n) / farthest);
    const h = m.at * born;
    v.n.y = v.n.fy = v.grp.position.y = h + lift;
    const color = colorOf(v, shaft), r = G5.columnRadius * shaft.w;
    const band = bandFloor(m, { block: BLOCK_HEIGHT, pause: CITY_PAUSE, still });
    const bandAlpha = bandPulse(m, { still });
    const work = m.sign === 'working' || m.sign === 'note';
    towers.push({ x: shaft.x, z: shaft.z, r, h, color, level: sessionLevelInfo(s as unknown as Parameters<typeof sessionLevelInfo>[0])?.key || 'basic', dimmed: !!v.dim,
      glass: m.glass, cumulative, band, way: m.way, work, bandAlpha, white: m.white, flash: m.flash });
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
