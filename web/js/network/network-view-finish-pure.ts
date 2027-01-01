import { VIEW_LIGHTS, PLAIN_SKIN } from './network-palette-pure.ts';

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
  towerEdge: string;
  towerEdgeMix: number;
  towerShade: string;
  towerShadeMix: number;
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
    towerEdge: ink('tower-edge', PLAIN_SKIN.towerEdge),
    towerEdgeMix: num('tower-edge-mix', 0, 1),
    towerShade: ink('tower-shade', PLAIN_SKIN.towerShade),
    towerShadeMix: num('tower-shade-mix', 0, 1),
    cross: ink('cross', ''),
    lights: {
      key: ink('light-key', lights.key),
      rim: ink('light-rim', lights.rim),
      sky: ink('light-sky', lights.sky),
      floor: ink('light-floor', lights.floor),
    },
  };
}
