
import { BANDS, bandsFar, bandsOf, bandTint, farProfile, fitName, lintelProfile, plinthProfile } from './network-bands-pure.ts';
import type { BandSession } from './network-bands-pure.ts';
import { drawBandBar, drawLintel, drawPlinth } from './network-style.ts';
import type { ScenePalette } from './network-palette.ts';

export { LABEL_K } from './network-bands-pure.ts'; // scene counts bands in its label budget

interface BandProfile {
  map: unknown;
  color: string;
  wU: number;
  hU: number;
  cyFrac: number;
  anchorY: number;
}
interface BandSprite {
  userData: { band?: string; far?: boolean; profiles?: BandProfile[] };
  renderOrder: number;
  material: { needsUpdate: boolean; map: unknown; color: { set(c: string): void } };
  center: { set(x: number, y: number): void };
  position: { set(x: number, y: number, z: number): void };
  scale: { set(x: number, y: number, z: number): void };
}
type Strip = (key: string, W: number, H: number, paint: (g: CanvasRenderingContext2D, W: number, H: number) => void) => unknown;
type Sprite = (map: unknown, color: string) => BandSprite;

const FONT = '700 84px "Geist Mono", "IBM Plex Mono", monospace';
let measure: CanvasRenderingContext2D | null = null;

function nameUnits(text: string): number {
  if (!measure) {
    const c = document.createElement('canvas');
    measure = c.getContext('2d') as CanvasRenderingContext2D;
    measure.font = FONT;
  }
  return measure.measureText(text).width / BANDS.PXU;
}

export function sessionBands(s: BandSession, toolKey: string, P: ScenePalette, strip: Strip, sprite: Sprite): [BandSprite, BandSprite | null] {
  const { lintel, plinth } = bandsOf(s, toolKey);
  const below = bandSprite(plinth.text, 'plinth', P, strip, sprite);
  const above = lintel ? bandSprite(lintel.text, 'lintel', P, strip, sprite, lintel.tint) : null;
  return [below, above];
}

function bandSprite(text: string, kind: 'lintel' | 'plinth', P: ScenePalette, strip: Strip, sprite: Sprite, tint: string | null = null): BandSprite {
  const profileOf = kind === 'lintel' ? lintelProfile : plinthProfile;
  const B = kind === 'lintel' ? BANDS.LINTEL : BANDS.PLINTH;
  const name = fitName(text, 2 * (B.max - B.margin), nameUnits);
  const profile = profileOf(nameUnits(name));
  const far = farProfile(kind);
  const key = kind === 'lintel' ? `lintel:${name}:${tint}:${P.version}` : `plinth:${name}:${P.version}`;
  const paint = (g: CanvasRenderingContext2D, W: number, H: number) => (kind === 'lintel'
    ? drawLintel(g, W, H, profile, name, bandTint(P, tint as string), P.fond, P.vif)
    : drawPlinth(g, W, H, profile, name, P.fond, P.vif));
  const plate = strip(key, Math.ceil(profile.wU * BANDS.PXU), Math.ceil(profile.hU * BANDS.PXU), paint);
  const bar = strip(`${kind}:bar:${P.version}`, Math.ceil(far.wU * BANDS.PXU),
    Math.ceil(far.hU * BANDS.PXU), (g: CanvasRenderingContext2D, W: number, H: number) => drawBandBar(g, W, H));
  const o = sprite(plate, '#ffffff');
  o.userData.band = kind;
  o.userData.profiles = [
    { map: plate, color: '#ffffff', ...profile },
    { map: bar, color: kind === 'lintel' ? bandTint(P, tint || 'compte-autre') : P.vif, ...far },
  ];
  o.renderOrder = 5; // above head, sign, and column so bands stay readable (#920)
  return o;
}

export function dressBands(v: { extras?: Array<{ obj: BandSprite }> }, s: number, headPx: number) {
  for (const e of v.extras || []) {
    const o = e.obj;
    if (!o.userData || !o.userData.band) continue;
    const far = bandsFar(o.userData.far || false, headPx); // hysteresis prevents blinking
    if (o.userData.far !== far) {
      o.userData.far = far;
      o.material.needsUpdate = true;
    }
    const p = o.userData.profiles![far ? 1 : 0];
    o.material.map = p.map;
    o.material.color.set(p.color);
    o.center.set(0.5, 1 - p.cyFrac); // anchor plate horizontally centered
    o.position.set(0, p.anchorY * BANDS.HEAD_K * s, 0);
    o.scale.set(p.wU * BANDS.HEAD_K * s, p.hU * BANDS.HEAD_K * s, 1);
  }
}
