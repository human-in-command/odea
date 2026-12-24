/*
 * Odea v2 — the user's interface, network-face-mesh.js:
 * the meshes of the face view and their material. No point has a height of its own: each
 * carries its instant, and the graphics card places it through the lens held on the instant
 * looked at (`lensDepth`), so moving in time changes one number.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { LENS_MS } from './network-forest-pure.js';
import { AT_LOWEST, REACH_MS } from './network-face-pure.js';

/** The height of the view, in scene units. */
export const FACE_HEIGHT = 2500;

const VERTEX = `
attribute float when, alpha, edge; attribute vec3 tint;
uniform float uAt, uNow, uReach, uLens, uHeight;
varying vec3 vColor; varying float vAlpha, vEdge, vAge;
float place(float t) { float q = (t - uAt) / uLens; return log(q + sqrt(q * q + 1.0)); }
void main() {
  float span = place(uNow) - place(uNow - uReach);
  float depth = (place(uNow) - place(when)) / span, at = (place(uNow) - place(uAt)) / span, to = min(at, ${AT_LOWEST});
  // the instant looked at is kept in sight, as inSight() does
  depth = depth <= at ? depth * to / max(at, 1e-6) : to + (depth - at) * (1.0 - to) / max(1.0 - at, 1e-4);
  vColor = tint; vAlpha = alpha; vEdge = edge; vAge = uAt - when;
  gl_Position = projectionMatrix * modelViewMatrix * vec4(position.x, position.y + uHeight * (1.0 - depth), position.z, 1.0);
}`;

const COLUMN = `
uniform float uDim;
varying vec3 vColor; varying float vAlpha, vEdge, vAge;
void main() {
  float line = 1.0 - smoothstep(0.2, 1.3, min(vEdge, 1.0 - vEdge) / max(fwidth(vEdge), 1e-5));
  // what came after the instant looked at stands back
  float later = vAge < 0.0 ? 0.28 : 1.0;
  gl_FragColor = vec4(mix(vColor, vec3(1.0), 0.16 * line * step(0.5, vAlpha)), clamp(vAlpha + 0.16 * line, 0.0, 1.0) * later * uDim);
}`;

// a message is a clean stroke: full near the lens, then a fine pale line down the period
const LINK = `
uniform float uDim;
varying vec3 vColor; varying float vAlpha, vEdge, vAge;
void main() {
  float age = abs(vAge), near = 1.0 - smoothstep(600.0, 2100.0, age), px = fwidth(vEdge);
  float wide = max(px, 0.5 * near);
  float inside = 1.0 - smoothstep(wide - 0.5 * px, wide + 0.5 * px, abs(vEdge - 0.5));
  float a = mix(0.48, 0.9, near) * (1.0 - 0.4 * smoothstep(4500.0, 28800.0, age)) * (vAge < 0.0 ? 0.45 : 1.0) * uDim * vAlpha;
  if (a * inside < 0.005) discard;
  gl_FragColor = vec4(vColor, a * inside);
}`;

// a birth is a hair, pale: a column always speaks louder
const BRANCH = `
uniform float uDim;
varying vec3 vColor; varying float vAlpha, vEdge, vAge;
void main() {
  gl_FragColor = vec4(vColor, vAlpha * (vAge < 0.0 ? 0.3 : 1.0) * uDim);
}`;

/** The numbers shared by every mesh of the view: change them once, everything follows. */
export function faceUniforms() {
  return { uAt: { value: 0 }, uNow: { value: 0 }, uReach: { value: REACH_MS / 1000 }, uLens: { value: LENS_MS / 1000 },
    uHeight: { value: FACE_HEIGHT } };
}

export const emptyShape = () => /** @type {Record<string, number[]>} */ ({ position: [], when: [], tint: [], alpha: [], edge: [] });

/** One vertex: its place, its instant in seconds, its color, its opacity and its place across. */
export function vertex(/** @type {any} */ shape, /** @type {any} */ x, /** @type {any} */ dy, /** @type {any} */ z, /** @type {any} */ when, /** @type {any} */ color, /** @type {any} */ alpha, /** @type {any} */ edge) {
  shape.position.push(x, dy, z);
  shape.when.push(when);
  shape.tint.push(color.r, color.g, color.b);
  shape.alpha.push(alpha);
  shape.edge.push(edge);
}

/**
 * The mesh of a shape. `kind`: 'column' (seen as matter) or 'link' (a message).
 *
 * @param {any} THREE @param {ReturnType<typeof emptyShape>} shape @param {'column'|'link'|'branch'} kind
 * @param {object} shared `faceUniforms()` @param {{value: number}} dim
 */
export function faceMesh(THREE, shape, kind, shared, dim) {
  const geometry = new THREE.BufferGeometry();
  for (const [name, size] of [['position', 3], ['when', 1], ['tint', 3], ['alpha', 1], ['edge', 1]]) {
    geometry.setAttribute(name, new THREE.Float32BufferAttribute(shape[name], size));
  }
  const link = kind === 'link';
  const material = new THREE.ShaderMaterial({ vertexShader: VERTEX, fragmentShader: link ? LINK : kind === 'branch' ? BRANCH : COLUMN,
    transparent: true, depthWrite: false, side: link || kind === 'branch' ? THREE.DoubleSide : THREE.FrontSide,
    uniforms: { ...shared, uDim: dim } });
  const mesh = new THREE.Mesh(geometry, material);
  mesh.frustumCulled = false;
  return mesh;
}

/** A hexagonal column through levels `{when, r, color, alpha}`, its faces turned outwards. */
export function addColumn(/** @type {any} */ shape, /** @type {any} */ x, /** @type {any} */ z, /** @type {any} */ levels) {
  for (let i = 0; i + 1 < levels.length; i++) {
    const low = levels[i], high = levels[i + 1];
    for (let k = 0; k < 6; k++) {
      const u = k / 6 * Math.PI * 2 + Math.PI / 6, v = u + Math.PI / 3, mid = (u + v) / 2;
      // a tint per side, for the facets to show
      const shade = 0.55 + 0.45 * (0.6 + 0.4 * Math.max(0, Math.cos(mid) * -0.62 + Math.sin(mid) * 0.78));
      const put = (/** @type {any} */ level, /** @type {any} */ angle, /** @type {any} */ across) => vertex(shape, x + Math.cos(angle) * level.r, 0, z + Math.sin(angle) * level.r, level.when,
        { r: level.color.r * shade, g: level.color.g * shade, b: level.color.b * shade }, level.alpha, across);
      put(low, u, 0); put(high, u, 0); put(high, v, 1);
      put(low, u, 0); put(high, v, 1); put(low, v, 1);
    }
  }
}

/** A flat hexagon at an instant. */
export function addCap(/** @type {any} */ shape, /** @type {any} */ x, /** @type {any} */ z, /** @type {any} */ r, /** @type {any} */ when, /** @type {any} */ color, /** @type {any} */ alpha) {
  for (let k = 0; k < 6; k++) {
    const u = k / 6 * Math.PI * 2 + Math.PI / 6, v = u + Math.PI / 3;
    vertex(shape, x, 0, z, when, color, alpha, 0.5);
    vertex(shape, x + Math.cos(v) * r, 0, z + Math.sin(v) * r, when, color, alpha, 0.5);
    vertex(shape, x + Math.cos(u) * r, 0, z + Math.sin(u) * r, when, color, alpha, 0.5);
  }
}

const rnd = (/** @type {any} */ s) => { const v = Math.sin(s * 127.1) * 43758.5453; return v - Math.floor(v); };

/**
 * The curve of a link from one column to another: where its two edges stand at a share `q` of
 * the way. `from` the human, it comes down from higher.
 */
export function linkCurve(/** @type {any} */ a, /** @type {any} */ b, /** @type {any} */ seed, /** @type {any} */ fromHuman, /** @type {any} */ wide) {
  const sag = 30 + 50 * rnd(seed + 1), bow = (rnd(seed + 2) - 0.35) * 90, rise = fromHuman ? -20 : 0;
  return (/** @type {any} */ q, /** @type {any} */ up) => {
    const arc = 4 * q * (1 - q);
    return [a.x + (b.x - a.x) * q,
      rise * (1 - q * q * (3 - 2 * q)) - sag * arc * (fromHuman ? 0.3 : 1) + (up - 0.5) * wide,
      a.z + (b.z - a.z) * q + bow * arc];
  };
}

/** A link at an instant. */
export function addLink(/** @type {any} */ shape, /** @type {any} */ curve, /** @type {any} */ when, /** @type {any} */ color) {
  const n = 16;
  for (let i = 0; i < n; i++) {
    const put = (/** @type {any} */ q, /** @type {any} */ up) => { const p = curve(q, up); vertex(shape, p[0], p[1], p[2], when, color, 1, up); };
    put(i / n, 0); put((i + 1) / n, 0); put((i + 1) / n, 1);
    put(i / n, 0); put((i + 1) / n, 1); put(i / n, 1);
  }
}

/** A short branch leaving one column lower down and rising into the foot of another. */
export function addBranch(/** @type {any} */ shape, /** @type {any} */ a, /** @type {any} */ b, /** @type {any} */ when, /** @type {any} */ color, /** @type {any} */ alpha, /** @type {any} */ width) {
  const n = 10, at = (/** @type {any} */ q, /** @type {any} */ up) => [a.x + (b.x - a.x) * q, -90 * (1 - q) * (1 - q) + (up - 0.5) * width, a.z + (b.z - a.z) * q];
  for (let i = 0; i < n; i++) {
    const put = (/** @type {any} */ q, /** @type {any} */ up) => { const p = at(q, up); vertex(shape, p[0], p[1], p[2], when, color, alpha, up); };
    put(i / n, 0); put((i + 1) / n, 0); put((i + 1) / n, 1);
    put(i / n, 0); put((i + 1) / n, 1); put(i / n, 1);
  }
}

/** A flat line lying level at an instant, from one point of the ground to another. */
export function addLine(/** @type {any} */ shape, /** @type {any} */ a, /** @type {any} */ b, /** @type {any} */ when, /** @type {any} */ color, /** @type {any} */ alpha, /** @type {any} */ width) {
  const dx = b.x - a.x, dz = b.z - a.z, long = Math.hypot(dx, dz) || 1, nx = -dz / long * width, nz = dx / long * width;
  const put = (/** @type {any} */ p, /** @type {any} */ side, /** @type {any} */ across) => vertex(shape, p.x + nx * side, 0, p.z + nz * side, when, color, alpha, across);
  put(a, -1, 0); put(b, -1, 0); put(b, 1, 1);
  put(a, -1, 0); put(b, 1, 1); put(a, 1, 1);
}
