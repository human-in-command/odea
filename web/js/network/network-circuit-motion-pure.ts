import type { SessionSign } from './network-signs-pure.ts';

export type Motion = {sign: SessionSign, at: number, full: number, run: number, aim: {goal: number, target: number}|null, way: 1|-1, white: number, flash: number, glass: boolean, turn: {to: boolean, t: number}|null, phase: 'down'|'up'|null, from: number, t: number};

const NOTE_PASSES = 14, TURN_S = 0.7, DOWN_S = 2.6, UP_S = 1.8, WHITEN_S = 4, FADE_S = 0.7;
const PULSE_S = 4, PULSE_MIN = 0.25, PULSE_MAX = 0.9, PULSE_STILL = 0.65;
const FLASHES = 5;

const unit = (x: number) => Math.max(0, Math.min(1, x));
const smooth = (x: number) => { const u = unit(x); return u * u * (3 - 2 * u); };

export function bandPasses(tokensPerMinute: number): number {
  return Math.max(3, Math.min(48, 14 * Math.sqrt(Math.max(0, tokensPerMinute) / 1000)));
}

export function backgroundRun(stoppedAt: string | number | null | undefined): number {
  const ms = typeof stoppedAt === 'number' ? stoppedAt : stoppedAt ? Date.parse(stoppedAt) : NaN;
  if (!Number.isFinite(ms)) return 0.5;
  const sec = Math.floor(ms / 1000);
  const hash = (Math.imul(sec ^ (sec >>> 16), 2654435761) >>> 0);
  return hash / 4294967296;
}

const isGlass = (sign: SessionSign) => sign === 'cold' || sign === 'hibernated';

export function settled(sign: SessionSign, full: number, block: number, stoppedAt?: string | number | null): Motion {
  return { sign, full, at: sign === 'hibernated' ? block : full,
    run: sign === 'background' ? backgroundRun(stoppedAt) : 0,
    aim: null,
    way: sign === 'note' ? -1 : 1,
    white: sign === 'note' ? 1 : 0, flash: 0, glass: isGlass(sign),
    turn: null, phase: null, from: full, t: 0 };
}

function turnTo(m: Motion, to: boolean, flash: boolean) {
  if ((m.turn ? m.turn.to : m.glass) === to) return;
  if (!flash) Object.assign(m, { glass: to, turn: null, flash: 0 });
  else m.turn = { to, t: m.turn ? 1 - m.turn.t : 0 };
}

export function retarget(m: Motion, sign: SessionSign, full: number, { block, pause, flash = true, stoppedAt }: {block: number, pause: number, flash?: boolean, stoppedAt?: string | number | null}) {
  m.full = full;
  if (sign === m.sign) return;
  const was = m.sign, sinking = was === 'hibernated' || m.phase === 'down';
  m.sign = sign;
  m.t = 0;
  m.phase = null;
  m.aim = null;
  if (sign === 'hibernated') {
    if (m.at > block + 0.5) Object.assign(m, { phase: 'down', from: m.at });
    else { m.at = block; turnTo(m, true, true); }
    return;
  }
  if (sinking) Object.assign(m, { phase: 'up', from: m.at, white: 0 });
  turnTo(m, sign === 'cold', flash);
  if (sign === 'working') Object.assign(m, { run: 0, way: 1 });
  if (sign === 'background') {
    const target = backgroundRun(stoppedAt);
    if (was === 'working') {
      const floors = Math.max(1, Math.ceil(m.at / block - 0.01));
      m.aim = { goal: (Math.floor(target * floors) + 0.5) / (floors + pause), target };
    } else {
      m.run = target;
    }
    m.way = 1;
  }
  if (sign === 'note') {
    const floors = Math.max(1, Math.ceil(m.at / block - 0.01));
    m.run = was === 'working' ? unit((floors - m.run * (floors + pause)) / (floors + 1)) : 0;
    m.way = -1;
  }
}

export function step(m: Motion, dt: number, { rate, block }: {rate: number, block: number}) {
  m.t += dt;
  if (m.sign !== 'note') m.white = Math.max(0, m.white - dt / FADE_S);
  if (m.turn) {
    m.turn.t += dt / TURN_S;
    m.flash = Math.sin(Math.PI * unit(m.turn.t));
    if (m.turn.t >= 0.5) m.glass = m.turn.to;
    if (m.turn.t >= 1) Object.assign(m, { turn: null, flash: 0 });
  }
  if (m.phase === 'down') {
    const p = unit(m.t / DOWN_S);
    m.at = m.from + (block - m.from) * smooth(p);
    if (p >= 1) { m.phase = null; turnTo(m, true, true); }
    return;
  }
  if (m.phase === 'up') {
    m.at = m.from + (m.full - m.from) * smooth(m.t / UP_S);
    if (m.t >= UP_S) Object.assign(m, { phase: null, t: 0 });
    return;
  }
  const to = m.sign === 'hibernated' ? block : m.full;
  m.at = Math.abs(to - m.at) < 0.05 ? to : m.at + (to - m.at) * unit(dt * 3);
  if (m.sign === 'note') m.white = Math.max(m.white, unit(m.t / WHITEN_S));
  if (m.turn) return;
  if (m.sign === 'working') m.run = (m.run + dt * bandPasses(rate) / 60) % 1;
  if (m.sign === 'background' && m.aim) {
    const adv = dt * bandPasses(rate) / 60;
    const prev = m.run, goal = m.aim.goal;
    if (adv >= 1 || (prev <= goal ? prev + adv >= goal : prev + adv >= 1 + goal)) {
      m.run = m.aim.target;
      m.aim = null;
      m.t = 0;
    } else {
      m.run = (prev + adv) % 1;
    }
  }
  if (m.sign === 'note') m.run = (m.run + dt * NOTE_PASSES / 60) % 1;
}

export function bandFloor(m: Motion, { block, pause, still = false }: {block: number, pause: number, still?: boolean}): number {
  if ((m.sign !== 'working' && m.sign !== 'note' && m.sign !== 'background') || m.turn || m.phase) return -9;
  const floors = Math.max(1, Math.ceil(m.at / block - 0.01));
  if (m.sign === 'background') {
    if (m.aim && !still) return m.run * (floors + pause);
    return Math.floor((m.aim ? m.aim.target : m.run) * floors) + 0.5;
  }
  if (still) return Math.floor(floors * 0.6) + 0.5;
  return m.way > 0 ? m.run * (floors + pause) : floors - m.run * (floors + 1);
}

export function bandPulse(m: Motion, { still = false }: { still?: boolean } = {}): number {
  if (m.turn || m.phase) return 0;
  if (m.sign === 'working' || m.sign === 'note') return 1;
  if (m.sign !== 'background') return 0;
  if (still) return PULSE_STILL;
  if (m.aim) return 1;
  return PULSE_MIN + (PULSE_MAX - PULSE_MIN) * (0.5 + 0.5 * Math.cos(2 * Math.PI * m.t / PULSE_S));
}

export function crowdedSeconds(ends: number[], now: number): Set<number> {
  const count: Map<number, number> = new Map();
  for (const end of ends.filter((e) => e <= now && now - e < 2000)) count.set(Math.floor(end / 1000), (count.get(Math.floor(end / 1000)) || 0) + 1);
  return new Set([...count].filter(([, n]) => n > FLASHES).map(([second]) => second));
}

export function opened(seconds: number, share: number) {
  const u = unit((seconds - 1.9 * unit(share)) / 0.75);
  return 1 - (1 - u) ** 3 + Math.sin(u * Math.PI) * 0.05;
}

export const OPENING_S = 2.7;

export function advanceOpening(opening: number|null, dt: number): number|null {
  if (opening === null) return null;
  const next = opening + Math.max(0, dt);
  return next > OPENING_S ? null : next;
}
