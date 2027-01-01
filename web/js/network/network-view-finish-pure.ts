import { VIEW_LIGHTS } from './network-palette-pure.ts';

export interface ViewLights { key: string; rim: string; sky: string; floor: string }

export interface ViewFinish {
  rough: number;
  metal: number;
  env: number;
  glow: number;
  trackWidth: number;
  groundFill: number;
  groundRim: number;
  plateLine: number;
  towerEdgeMix: number;
  towerShadeMix: number;
  towerSheen: number;
  towerFlat: number;
  towerHollow: number;
  towerLine: number;
  cross: string;
  lights: ViewLights;
}

export function viewFinish(readVar: (name: string) => string, clair: boolean): ViewFinish {
  const num = (name: string, fallback: number, max: number): number => {
    const raw = readVar(`--view-${name}`);
    const value = Number(raw);
    return raw && Number.isFinite(value) ? Math.min(max, Math.max(0, value)) : fallback;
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
    plateLine: num('plate-line', 1, 3),
    towerEdgeMix: num('tower-edge-mix', 0, 1),
    towerShadeMix: num('tower-shade-mix', 0, 1),
    towerSheen: num('tower-sheen', 0, 1),
    towerFlat: num('tower-flat', 0, 1),
    towerHollow: num('tower-hollow', 0, 0.7),
    towerLine: num('tower-line', 1, 2.5),
    cross: ink('cross', ''),
    lights: {
      key: ink('light-key', lights.key),
      rim: ink('light-rim', lights.rim),
      sky: ink('light-sky', lights.sky),
      floor: ink('light-floor', lights.floor),
    },
  };
}
