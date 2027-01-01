import { PLATE_SHAPES, ROOFS, VIEW_LIGHTS } from './network-palette-pure.ts';
import type { ProjectTone } from '../core/tints-pure.ts';

export interface ViewLights { key: string; rim: string; sky: string; floor: string }

export interface ViewFinish {
  rough: number;
  metal: number;
  env: number;
  glow: number;
  trackWidth: number;
  groundFill: number;
  groundRim: number;
  groundSolid: number;
  plateLine: number;
  towerEdgeMix: number;
  towerLine: number;
  roof: string;
  roofDepth: number;
  footFlare: number;
  groundSides: number;
  plateShape: string;
  tone: ProjectTone;
  cross: string;
  lights: ViewLights;
}

export function viewFinish(readVar: (name: string) => string, clair: boolean): ViewFinish {
  const num = (name: string, fallback: number, max: number): number => {
    const raw = readVar(`--view-${name}`);
    const value = Number(raw);
    return raw && Number.isFinite(value) ? Math.min(max, Math.max(0, value)) : fallback;
  };
  const signed = (name: string, fallback: number, limit: number): number => {
    const raw = readVar(`--view-${name}`);
    const value = Number(raw);
    return raw && Number.isFinite(value) ? Math.min(limit, Math.max(-limit, value)) : fallback;
  };
  const pick = (name: string, allowed: string[]): string => {
    const raw = readVar(`--view-${name}`);
    return allowed.includes(raw) ? raw : allowed[0];
  };
  const ink = (name: string, fallback: string): string => readVar(`--view-${name}`) || fallback;
  const lights = clair ? VIEW_LIGHTS.light : VIEW_LIGHTS.dark;
  return {
    rough: num('finish-rough', 1, 8),
    metal: num('finish-metal', 1, 1.2),
    env: num('finish-env', 1, 3),
    glow: num('finish-glow', 1, 5),
    trackWidth: num('track-width', 1, 2),
    groundFill: num('ground-fill', 1, 5),
    groundRim: num('ground-rim', 1, 4),
    groundSolid: num('ground-solid', 0, 1),
    plateLine: num('plate-line', 1, 3),
    towerEdgeMix: num('tower-edge-mix', 0, 1),
    towerLine: num('tower-line', 1, 2.5),
    roof: pick('roof', ROOFS),
    roofDepth: num('roof-depth', 0, 2.5),
    footFlare: num('foot-flare', 0, 0.8),
    groundSides: Math.round(num('ground-sides', 0, 12)),
    plateShape: pick('plate-shape', PLATE_SHAPES),
    tone: {
      chroma: num('tone-chroma', 1, 2),
      spread: num('tone-spread', 1, 2),
      light: signed('tone-light', 0, 0.2),
      warm: signed('tone-warm', 0, 0.1),
    },
    cross: ink('cross', ''),
    lights: {
      key: ink('light-key', lights.key),
      rim: ink('light-rim', lights.rim),
      sky: ink('light-sky', lights.sky),
      floor: ink('light-floor', lights.floor),
    },
  };
}
