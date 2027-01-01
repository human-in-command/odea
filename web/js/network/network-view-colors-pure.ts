import { freeColor, nearGold, rankedShade, sceneTint, LIGHT_SCENE_BACKGROUNDS } from '../core/tints-pure.ts';


export type RGB = [number, number, number];

function parseHex(hex: string): RGB | null {
  const m = /^#([0-9a-f]{6})$/i.exec(hex);
  if (!m) return null;
  const n = parseInt(m[1], 16);
  return [((n >> 16) & 255) / 255, ((n >> 8) & 255) / 255, (n & 255) / 255];
}

function toHex(c: RGB): string {
  return '#' + c.map((v) => Math.round(Math.min(1, Math.max(0, v)) * 255).toString(16).padStart(2, '0')).join('');
}

function luminance(c: RGB): number {
  return 0.3 * c[0] + 0.59 * c[1] + 0.11 * c[2];
}

function lighten(hex: string, divide: boolean, maxLuminance: number): string | null {
  const c = parseHex(hex);
  if (!c) return null;
  const top = divide ? Math.max(...c) : 1;
  if (top === 0) return toHex([0, 0, 0]);
    const power = (x: number) => (x / top) ** 1.7;
  const v = ([power(c[0]), power(c[1]), power(c[2])] as RGB);
  const factor = Math.min(1, maxLuminance / luminance(v));
  const out = ([v[0] * factor, v[1] * factor, v[2] * factor] as RGB);
  return toHex(out);
}

export function lightProjectColor(hex: string): string | null {
  return lighten(hex, true, 0.36);
}

export function darkSessionColor({ color_hex: hex, color_slot: slot }: {color_hex?: string|null, color_slot?: number|null}, slots: string[]): string | null {
  const own = freeColor(hex);
  return own && !nearGold(own) ? sceneTint(own, false) : slot == null ? null : slots[slot % slots.length];
}

export function lightProjectOf(session: {color_hex?: string|null, color_slot?: number|null}, slots: string[]): string | null {
  const own = freeColor(session.color_hex);
  if (own && !nearGold(own)) {
    const dark = sceneTint(own, false);
    return dark ? lightProjectColor(dark) : null;
  }
  return session.color_slot == null ? null : slots[session.color_slot % slots.length];
}

export function lightSessionColor(session: {color_hex?: string|null, color_slot?: number|null, shade?: number|null}, slots: string[], tone: (hex: string) => string = (hex) => hex): string | null {
  const project = lightProjectOf(session, slots);
  return rankedShade(project && tone(project), session.shade, LIGHT_SCENE_BACKGROUNDS);
}
