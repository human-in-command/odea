
import { BANDS, bandsFar, bandsOf, bandTint, farProfile, fitName, lintelProfile, plinthProfile } from './network-bands-pure.js';
import { drawBandBar, drawLintel, drawPlinth } from './network-style.js';

export { LABEL_K } from './network-bands-pure.js'; // scene counts bands in its label budget

/** @typedef {import('./network-style-3d.js').Lib3d} Lib3d */
/** @typedef {import('./network-palette.js').ScenePalette} ScenePalette */
/** @typedef {(key: string, W: number, H: number, paint: (g: CanvasRenderingContext2D, W: number, H: number) => void) => Lib3d} Strip */
/** @typedef {(map: Lib3d, color: string) => Lib3d} Sprite */

const FONT = '700 84px "Geist Mono", "IBM Plex Mono", monospace';
/** @type {CanvasRenderingContext2D|null} */
let measure = null;

/**
 * @param {string} text
 */
function nameUnits(text) {
  if (!measure) {
    const c = document.createElement('canvas');
    measure = /** @type {CanvasRenderingContext2D} */ (c.getContext('2d'));
    measure.font = FONT;
  }
  return measure.measureText(text).width / BANDS.PXU;
}

/**
 * @param {import('./network-bands-pure.js').BandSession} s
 * @param {string} toolKey
 * @param {ScenePalette} P @param {Strip} strip @param {Sprite} sprite
 * @returns {[Lib3d, Lib3d|null]}
 */
export function sessionBands(s, toolKey, P, strip, sprite) {
  const { lintel, plinth } = bandsOf(s, toolKey);
  const below = bandSprite(plinth.text, 'plinth', P, strip, sprite);
  const above = lintel ? bandSprite(lintel.text, 'lintel', P, strip, sprite, lintel.tint) : null;
  return [below, above];
}

/**
 * @param {string} text @param {'lintel'|'plinth'} kind @param {ScenePalette} P
 * @param {Strip} strip @param {Sprite} sprite @param {string|null} [tint]
 */
function bandSprite(text, kind, P, strip, sprite, tint = null) {
  const profileOf = kind === 'lintel' ? lintelProfile : plinthProfile;
  const B = kind === 'lintel' ? BANDS.LINTEL : BANDS.PLINTH;
  const name = fitName(text, 2 * (B.max - B.margin), nameUnits);
  const profile = profileOf(nameUnits(name));
  const far = farProfile(kind);
  const key = kind === 'lintel' ? `lintel:${name}:${tint}:${P.version}` : `plinth:${name}:${P.version}`;
  const paint = (/** @type {CanvasRenderingContext2D} */ g, /** @type {number} */ W, /** @type {number} */ H) => (kind === 'lintel'
    ? drawLintel(g, W, H, profile, name, bandTint(P, /** @type {string} */ (tint)), P.fond, P.vif)
    : drawPlinth(g, W, H, profile, name, P.fond, P.vif));
  const plate = strip(key, Math.ceil(profile.wU * BANDS.PXU), Math.ceil(profile.hU * BANDS.PXU), paint);
  const bar = strip(`${kind}:bar:${P.version}`, Math.ceil(far.wU * BANDS.PXU),
    Math.ceil(far.hU * BANDS.PXU), (/** @type {CanvasRenderingContext2D} */ g, /** @type {number} */ W,
    /** @type {number} */ H) => drawBandBar(g, W, H));
  const o = sprite(plate, '#ffffff');
  o.userData.band = kind;
  o.userData.profiles = [
    { map: plate, color: '#ffffff', ...profile },
    { map: bar, color: kind === 'lintel' ? bandTint(P, tint || 'compte-autre') : P.vif, ...far },
  ];
  o.renderOrder = 5; // above head, sign, and column so bands stay readable (#920)
  return o;
}

/**
 * @param {{extras?: Array.<{obj: Lib3d}>}} v
 * @param {number} s @param {number} headPx
 */
export function dressBands(v, s, headPx) {
  for (const e of v.extras || []) {
    const o = e.obj;
    if (!o.userData || !o.userData.band) continue;
    const far = bandsFar(o.userData.far || false, headPx); // hysteresis prevents blinking
    if (o.userData.far !== far) {
      o.userData.far = far;
      o.material.needsUpdate = true;
    }
    const p = o.userData.profiles[far ? 1 : 0];
    o.material.map = p.map;
    o.material.color.set(p.color);
    o.center.set(0.5, 1 - p.cyFrac); // anchor plate horizontally centered
    o.position.set(0, p.anchorY * BANDS.HEAD_K * s, 0);
    o.scale.set(p.wU * BANDS.HEAD_K * s, p.hU * BANDS.HEAD_K * s, 1);
  }
}
