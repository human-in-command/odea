import type { Axis, Project, Lineage } from './network-temporal-pure.ts';
import { stepAt } from './network-temporal-pure.ts';

const HOUR_MS = 3600000;
const TICK_HOURS = [1, 2, 3, 4, 6, 12];
const TICK_ROOM = 62;
const NARROW = 640;
export const RIBBON_Y = 26;
const FLOWS_TOP = 52;
const BOTTOM = 8;
const ROW = 26, ROW_NARROW = 38;
const INDENT = 12, INDENT_MAX = 3;
const NAME_ROOM = 18;
const LEVELS = [0.15, 0.5];
const LEVEL_HALF = [2, 4.5, 8];



export type Frame = { width: number; left: number; right: number; narrow: boolean };
export type Lane = { key: string; y: number; half: number; nameY: number };
export type Row = { id: string; y: number; nameY: number; indent: number };
export type Tick = { atMs: number; day: boolean };

const r1 = (n: number) => Math.round(n * 10) / 10;
const clamp = (v: number, lo: number, hi: number) => Math.min(hi, Math.max(lo, v));

export function frameOf(width: number): Frame {
  const narrow = width < NARROW;
  return { width, narrow, left: narrow ? 12 : clamp(width * 0.18, 150, 250), right: width - (narrow ? 14 : 30) };
}

export function xOf(axis: Axis, frame: Frame, atMs: number): number {
  return frame.left + ((atMs - axis.startMs) / (axis.endMs - axis.startMs)) * (frame.right - frame.left);
}

export function timeAt(axis: Axis, frame: Frame, x: number): number | null {
  const t = axis.startMs + ((x - frame.left) / (frame.right - frame.left)) * (axis.endMs - axis.startMs);
  return t < axis.startMs || t > axis.nowMs ? null : t;
}

export function ticksOf(axis: Axis, frame: Frame): Tick[] {
  const hours = (axis.endMs - axis.startMs) / HOUR_MS, room = frame.right - frame.left;
  const fits = (step: number) => (room / hours) * step >= TICK_ROOM;
  const step = hours > 48 ? 24 : TICK_HOURS.find(fits) || 24;
  const days = step === 24 && !fits(24) ? 2 : 1;
  const d = new Date(axis.startMs);
  d.setMinutes(0, 0, 0);
  d.setHours(step === 24 ? 0 : Math.floor(d.getHours() / step) * step);
    const out: Tick[] = [];
  for (let n = 0; d.getTime() <= axis.endMs; n += 1) {
    if (d.getTime() >= axis.startMs && n % days === 0) out.push({ atMs: d.getTime(), day: d.getHours() === 0 });
    d.setHours(d.getHours() + step);
  }
  return out;
}

export function smoothed(values: ArrayLike<number>): number[] {
  return Array.from(values, (v, i) => {
    const before = i > 0 ? values[i - 1] : v, after = i + 1 < values.length ? values[i + 1] : v;
    return (before + 2 * v + after) / 4;
  });
}

export function lanesOf(projects: Project[], frame: Frame, height: number): { lanes: Lane[], peak: number, height: number } {
  const peaks = projects.map((p) => Math.sqrt(Math.max(0, ...smoothed(p.value))));
  const top = Math.max(0, ...peaks), sum = peaks.reduce((a, b) => a + b, 0);
  const least = frame.narrow ? 40 : 34, name = frame.narrow ? NAME_ROOM : 0;
  const room = Math.max(0, height - FLOWS_TOP - BOTTOM - least * projects.length);
  let y = FLOWS_TOP;
  const lanes = projects.map((p, i) => {
    const tall = least + Math.min(130, sum > 0 ? (room * peaks[i]) / sum : 0);
    const lane = { key: p.key, y: r1(y + name + (tall - name) / 2), nameY: r1(frame.narrow ? y + name / 2 : y + tall / 2),
      half: r1((tall - name) / 2 - 3) };
    y += tall;
    return lane;
  });
  const scale = Math.min(...lanes.map((l, i) => (peaks[i] > 0 ? l.half / peaks[i] : Infinity)));
  lanes.forEach((l, i) => { l.half = Number.isFinite(scale) ? r1(peaks[i] * scale) : 0; });
  return { lanes, peak: top * top, height: Math.max(height, Math.ceil(y + BOTTOM)) };
}

export function riverPath(values: ArrayLike<number>, axis: Axis, frame: Frame, lane: Lane): string {
  const smooth = smoothed(values), peak = Math.max(0, ...smooth);
  const thick = (v: number) => (peak > 0 && v > 0 ? Math.max(0.8, Math.sqrt(v / peak) * lane.half) : 0.5);
  const last = Math.max(0, stepAt(axis, axis.nowMs));
    const points: [number, number][] = [[frame.left, thick(smooth[0] || 0)]];
  for (let i = 0; i < last; i += 1) points.push([xOf(axis, frame, axis.startMs + (i + 0.5) * axis.stepMs), thick(smooth[i])]);
  points.push([xOf(axis, frame, axis.nowMs), thick(smooth[last] || 0)]);
  const back = points.map(([x, h]) => ([x, -h] as [number, number])).reverse();
  return `M${curve(points, lane.y, 'L')}L${curve(back, lane.y, 'L')}Z`;
}

function curve(points: [number, number][], y: number, join: string): string {
  const at = (x: number, h: number) => `${r1(x)} ${r1(y - h)}`;
  const last = points.length - 1;
  let out = at(...points[0]);
  for (let i = 1; i < last; i += 1) {
    const [x, h] = points[i], [nx, nh] = points[i + 1];
    out += `Q${at(x, h)} ${at((x + nx) / 2, (h + nh) / 2)}`;
  }
  return `${out}${join}${at(...points[last])}`;
}

export function goldOf(pulses: import('./network-temporal-pure.ts').Pulse[], axis: Axis, frame: Frame, lanes: Lane[]): { ribbon: { x: number, half: number }[], drops: string, dots: { x: number, y: number }[] } {
  const laneOf = new Map(lanes.map((l) => [l.key, l]));
  const most = Math.max(1, ...pulses.map((p) => p.count));
    const ribbon: { x: number, half: number }[] = [];
    const dots: { x: number, y: number }[] = [];
  let drops = '';
  for (const p of pulses) {
    const x = r1(Math.min(xOf(axis, frame, p.atMs), xOf(axis, frame, axis.nowMs)));
    ribbon.push({ x, half: r1(2.5 + 5.5 * Math.sqrt(p.count / most)) });
    const reached = p.projects.flatMap((key) => laneOf.get(key) || []);
    for (const lane of reached) dots.push({ x, y: lane.y });
    if (reached.length) drops += `M${x} ${RIBBON_Y + 9}V${Math.max(...reached.map((l) => l.y))}`;
  }
  return { ribbon, drops, dots };
}

export function archPath(x: number, y0: number, y1: number, frame: Frame): string {
  const bend = Math.min(70, 14 + Math.abs(y1 - y0) * 0.35);
  const side = x + bend > frame.right ? -bend : bend;
  return `M${r1(x)} ${r1(y0)}C${r1(x + side)} ${r1(y0)} ${r1(x + side)} ${r1(y1)} ${r1(x)} ${r1(y1)}`;
}

export function diamondPath(x: number, y: number, size: number): string {
  return `M${r1(x)} ${r1(y - size)}L${r1(x + size)} ${r1(y)}L${r1(x)} ${r1(y + size)}L${r1(x - size)} ${r1(y)}Z`;
}

export function rowsOf(lineages: Lineage[], frame: Frame, height: number): { rows: Row[], height: number } {
  const least = frame.narrow ? ROW_NARROW : ROW;
  const room = (height - FLOWS_TOP - BOTTOM) / Math.max(1, lineages.length);
  const tall = clamp(room, least, least + 12);
  const rows = lineages.map((l, i) => {
    const top = FLOWS_TOP + i * tall;
    return { id: l.id, y: r1(frame.narrow ? top + NAME_ROOM + (tall - NAME_ROOM) / 2 : top + tall / 2),
      nameY: r1(frame.narrow ? top + NAME_ROOM / 2 : top + tall / 2), indent: Math.min(l.depth, INDENT_MAX) * INDENT };
  });
  return { rows, height: Math.max(height, Math.ceil(FLOWS_TOP + lineages.length * tall + BOTTOM)) };
}

export function lineagePaths(lineage: Lineage, axis: Axis, frame: Frame, y: number): { life: string, levels: string[] } {
  const life = lineage.spans.map((s) => `M${r1(xOf(axis, frame, s.startMs))} ${y}H${r1(xOf(axis, frame, s.endMs))}`).join('');
  const levels = LEVEL_HALF.map(() => '');
  const wide = (frame.right - frame.left) / axis.count, gap = wide > 5 ? 1 : 0;
  const nowX = xOf(axis, frame, axis.nowMs);
  lineage.value.forEach((v, i) => {
    if (!(v > 0)) return;
    const level = LEVELS.filter((t) => v >= t).length, half = LEVEL_HALF[level];
    const x = frame.left + i * wide, end = Math.min(x + wide - gap, nowX);
    if (end > x) levels[level] += `M${r1(x)} ${r1(y - half)}H${r1(end)}V${r1(y + half)}H${r1(x)}Z`;
  });
  return { life, levels };
}

export function launchPaths(lineages: Lineage[], rows: Row[], axis: Axis, frame: Frame): string {
  const yOf = new Map(rows.map((r) => [r.id, r.y]));
  let out = '';
  for (const l of lineages) {
    const start = l.spans[0]?.startMs, from = l.parent === null ? undefined : yOf.get(l.parent), to = yOf.get(l.id);
    if (from === undefined || to === undefined || start === undefined || start <= axis.startMs) continue;
    const x = xOf(axis, frame, start), back = Math.max(frame.left, x - 14);
    out += `M${r1(back)} ${from}C${r1(x - 4)} ${from} ${r1(back)} ${to} ${r1(x)} ${to}`;
  }
  return out;
}

export function lineAt<T extends { y: number }>(lines: T[], y: number): T | null {
  if (y < FLOWS_TOP) return null;
    let best: T | null = null;
  for (const l of lines) if (!best || Math.abs(l.y - y) < Math.abs(best.y - y)) best = l;
  return best;
}
