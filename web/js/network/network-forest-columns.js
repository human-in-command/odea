// @ts-check

import { STRIDE } from './network-forest-columns-pure.js';
import { toLight } from './network-forest-messages.js';

const VERTEX = `
attribute vec2 aDir; attribute vec2 aNrm; attribute float aU; attribute float aHol; attribute float aR;
attribute vec3 aCol; attribute vec4 aMeta; attribute vec2 aBase;
uniform float uAt; uniform float uOff; uniform float uN; uniform float uGlass; uniform sampler2D tState;
varying vec3 vC; varying float vU, vS, vE, vF, vH, vT, vY, vZ, vSt, vL;
void main() {
  vec4 s = texture2D(tState, vec2((aMeta.x + 0.5) / uN, 0.25));
  vec4 q = texture2D(tState, vec2((aMeta.x + 0.5) / uN, 0.75));
  float st = floor(s.r + 0.5);
  float cap = step(aU, -0.5);
  bool glass = st > 1.5 && st < 3.5;
  float keep = ((uGlass > 0.5) == glass) ? 1.0 : 0.0;
  if (st > 4.5 || (cap > 0.5 && (st > 3.5 || abs(-aU - 1.0 - s.b) > 0.5))) keep = 0.0;
  float baseY = aBase.x + uOff, topY = position.y + uOff, spanY = topY - baseY;
  float share = spanY > 0.0 ? clamp((uAt - baseY) / spanY, 0.0, 1.0) : 1.0;
  if (cap < 0.5 && baseY > uAt) keep = 0.0;
  float y = cap > 0.5 ? uAt : min(topY, uAt);
  float cut = spanY > 0.0 ? mix(aBase.y, aR, share) : aR;
  float thin = aMeta.w;
  float r = cap > 0.5 ? s.g : ((thin > 0.5 && abs(st - 3.0) > 0.5) ? 5.0 : cut);
  vec3 p = vec3(position.x + aDir.x * r, y, position.z + aDir.y * r);
  vec3 n3 = vec3(aNrm.x, 0.0, aNrm.y);
  vec3 nv = length(n3) > 0.0 ? normalize(mat3(viewMatrix) * n3) : normalize(mat3(viewMatrix) * vec3(0.0, 1.0, 0.0));
  vec4 v = viewMatrix * vec4(p, 1.0);
  vS = (0.30 + 0.70 * max(0.0, dot(nv, normalize(vec3(-0.62, 0.25, 0.72))))) * mix(0.62, 1.0, smoothstep(0.62, 0.98, aHol));
  vE = abs(dot(nv, normalize(-v.xyz)));
  vU = aU; vC = cap > 0.5 ? q.rgb : aCol; vF = cap > 0.5 ? q.a : aMeta.y; vH = aMeta.z; vT = thin; vY = p.y; vZ = -v.z; vSt = st; vL = s.a;
  gl_Position = keep > 0.5 ? projectionMatrix * v : vec4(2.0, 2.0, 2.0, 1.0);
}`;

const EDGE = `float e = vU < 0.0 ? 0.0 : vU > 1.5 ? smoothstep(0.55, 0.12, vE) : 1.0 - smoothstep(0.4, 1.7, min(vU, 1.0 - vU) / max(fwidth(vU), 1e-5));`;

const SOLID = `
uniform float uAt; uniform float uDist; uniform float uFocus; uniform float uFilter;
varying vec3 vC; varying float vU, vS, vE, vF, vH, vT, vY, vZ, vSt, vL;
void main() {
  float p = vSt, h = vF;
  float m = h < 0.5 ? 1.0 : h < 1.5 ? 0.5 : h < 2.5 ? 0.25 : h < 3.5 ? 0.13 : 0.6;
  float q = p < 0.5 ? 1.12 : p < 1.5 ? 0.86 : p < 2.5 ? 0.55 : p < 3.5 ? 0.52 : 0.48;
  vec3 rest = mix(vC, vec3(0.761, 0.749, 0.722), 0.28);
  vec3 hue = (p < 1.5 || p > 3.5) ? vC : rest;
  vec3 rim = p < 0.5 ? mix(vC, vec3(1.0), 0.62) : p < 1.5 ? vC * 0.72 : p < 2.5 ? hue * 0.62 : p < 3.5 ? hue * 0.58 : hue * 0.60;
  ${EDGE}
  float far = mix(0.48, 1.0, exp(-max(uAt - vY, 0.0) / 1000.0));
  float fog = mix(1.0, 0.45, smoothstep(1.0, 1.75, vZ / uDist));
  float dim = mix(1.0, mix(0.22, 1.0, vL), max(uFocus, uFilter));
  float stripes = 0.0;
  if (vU >= 0.0 && vF > 2.5 && vF < 3.5 && vSt < 3.5) {
    float z = vY / 9.0, w = fwidth(z);
    stripes = (1.0 - smoothstep(0.20, 0.20 + w, abs(fract(z) - 0.5))) * (1.0 - smoothstep(0.3, 0.9, w));
  }
  vec3 c = hue * vS * m * q;
  if (h < 0.5) c += hue * 0.10 * q;
  c += hue * 0.20 * q * stripes;
  c = mix(c, rim * (p < 0.5 ? 0.62 + 0.38 * m : 0.45 + 0.55 * m), e * (p < 0.5 ? 0.95 : 0.85));
  if (vT > 0.5 && (p < 2.5 || p > 3.5)) {
    c = mix(vC, vec3(1.0), 0.10) * 0.74 * mix(0.75, 1.0, far);
    if (stripes > 0.0) c = mix(c * 0.65, c + hue * 0.28, stripes);
  }
  if (vH > 0.5) c = mix(hue, vec3(1.0), 0.6) * q;
  gl_FragColor = vec4(c * fog * far * dim, 1.0);
}`;

const GLASS = `
uniform float uAt; uniform float uDist; uniform float uFocus; uniform float uFilter;
varying vec3 vC; varying float vU, vS, vE, vF, vH, vT, vY, vZ, vSt, vL;
void main() {
  float p = vSt;
  vec3 rest = mix(vC, vec3(0.761, 0.749, 0.722), 0.28);
  vec3 hue = (p < 1.5 || p > 3.5) ? vC : rest;
  ${EDGE}
  float thin = (vU >= 0.0 && vU <= 1.5) ? 1.0 - smoothstep(0.06, 0.30, fwidth(vU)) : 1.0;
  float far = mix(0.54, 1.0, exp(-max(uAt - vY, 0.0) / 1000.0));
  float fog = mix(1.0, 0.45, smoothstep(1.0, 1.75, vZ / uDist));
  float z = vY / 16.0, w = fwidth(z);
  float s = p > 2.5 ? (1.0 - smoothstep(0.20, 0.20 + w, abs(fract(z) - 0.5))) * (1.0 - smoothstep(0.3, 0.9, w)) : 0.0;
  float a = min(0.68, (0.18 + 0.32 * s) * (0.6 + 0.6 * vS) + 0.50 * e * thin);
  float dim = mix(1.0, mix(0.22, 1.0, vL), max(uFocus, uFilter));
  gl_FragColor = vec4(mix(hue, mix(hue, vec3(1.0), 0.25), e), a * fog * far * dim);
}`;

const GLOW_VERTEX = `
attribute vec2 aDir; attribute vec2 aNrm; attribute float aU; attribute float aHol; attribute float aR;
attribute vec3 aCol; attribute vec4 aMeta;
uniform float uAt; uniform float uOff; uniform float uN; uniform float uFilter; uniform sampler2D tState;
varying vec3 vC; varying float vX, vY;
void main() {
  vec4 s = texture2D(tState, vec2((aMeta.x + 0.5) / uN, 0.25));
  float top = min(uAt, aU + uOff);
  float y = mix(position.y + uOff, top, aNrm.x);
  vec3 w = vec3(position.x, y, position.z);
  vec3 d = normalize(cross(vec3(0.0, 1.0, 0.0), cameraPosition - w));
  w += d * aDir.x * aR;
  vX = aDir.x; vY = w.y; vC = aCol;
  bool on = floor(s.r + 0.5) < 0.5 && top > position.y + uOff && (uFilter < 0.5 || s.a > 0.5);
  gl_Position = on ? projectionMatrix * viewMatrix * vec4(w, 1.0) : vec4(2.0, 2.0, 2.0, 1.0);
}`;

const GLOW_FRAG = `
uniform float uAt, uFocus;
varying vec3 vC; varying float vX, vY;
void main() {
  float k = 1.0 - abs(vX);
  float a = k * k * 0.42 * mix(1.0, 0.55, smoothstep(0.0, 3300.0, uAt - vY)) * mix(1.0, 0.15, uFocus);
  gl_FragColor = vec4(mix(vC, vec3(1.0), 0.15), a);
}`;

/**
 * @param {any} THREE
 * @param {number} count
 * @returns {any} a texture of two rows, one texel per column: the state, the radius and the sides of the top, then the colour and the force at the instant
 */
function textureOf(THREE, count) {
  const t = new THREE.DataTexture(new Float32Array(8 * count), count, 2, THREE.RGBAFormat, THREE.FloatType);
  t.minFilter = THREE.NearestFilter;
  t.magFilter = THREE.NearestFilter;
  t.needsUpdate = true;
  return t;
}

/**
 * @param {any} THREE
 * @param {Float32Array} data the corners, STRIDE values each
 * @param {Uint32Array} index
 * @returns {any} the geometry of the corners
 */
function geometryOf(THREE, data, index) {
  const g = new THREE.BufferGeometry();
  const buf = new THREE.InterleavedBuffer(data, STRIDE);
  g.setAttribute('position', new THREE.InterleavedBufferAttribute(buf, 3, 0));
  g.setAttribute('aDir', new THREE.InterleavedBufferAttribute(buf, 2, 3));
  g.setAttribute('aNrm', new THREE.InterleavedBufferAttribute(buf, 2, 5));
  g.setAttribute('aU', new THREE.InterleavedBufferAttribute(buf, 1, 7));
  g.setAttribute('aHol', new THREE.InterleavedBufferAttribute(buf, 1, 8));
  g.setAttribute('aR', new THREE.InterleavedBufferAttribute(buf, 1, 9));
  g.setAttribute('aCol', new THREE.InterleavedBufferAttribute(buf, 3, 10));
  g.setAttribute('aMeta', new THREE.InterleavedBufferAttribute(buf, 4, 13));
  g.setAttribute('aBase', new THREE.InterleavedBufferAttribute(buf, 2, 17));
  g.setIndex(new THREE.BufferAttribute(index, 1));
  return g;
}

/**
 * @param {any} THREE
 * @returns {any} the columns of the forest: one object per view, its materials made once
 */
export function makeColumns(THREE, light = false) {
  const shared = { uAt: { value: 0 }, uOff: { value: 0 }, uN: { value: 1 }, uFocus: { value: 0 }, uFilter: { value: 0 }, tState: { value: textureOf(THREE, 1) } };
  const solid = new THREE.ShaderMaterial({ uniforms: { ...shared, uDist: { value: 1 }, uGlass: { value: 0 } },
    vertexShader: VERTEX, fragmentShader: SOLID, side: THREE.DoubleSide });
  const glass = new THREE.ShaderMaterial({ uniforms: { ...shared, uDist: { value: 1 }, uGlass: { value: 1 } },
    vertexShader: VERTEX, fragmentShader: GLASS, side: THREE.DoubleSide, transparent: true, depthWrite: false });
  const glow = new THREE.ShaderMaterial({ uniforms: shared, vertexShader: GLOW_VERTEX, fragmentShader: GLOW_FRAG,
    transparent: true, depthWrite: false, blending: THREE.AdditiveBlending });
  if (light) {
    toLight(solid, false, 0);
    toLight(glass, false, 0);
    toLight(glow, true, 0);
  }
  const group = new THREE.Group();
  const meshes = [new THREE.Mesh(geometryOf(THREE, new Float32Array(STRIDE), new Uint32Array(0)), solid),
    new THREE.Mesh(geometryOf(THREE, new Float32Array(STRIDE), new Uint32Array(0)), glass),
    new THREE.Mesh(geometryOf(THREE, new Float32Array(STRIDE), new Uint32Array(0)), glow)];
  meshes[0].renderOrder = 1;
  meshes[1].renderOrder = 2;
  meshes[2].renderOrder = 0.5;
  for (const m of meshes) {
    m.frustumCulled = false;
    group.add(m);
  }
  return { THREE, group, shared, solid, glass, glow, meshes, count: 1, light };
}

/**
 * @param {any} c the columns of the view
 * @param {{ vertices: Float32Array, indices: Uint32Array, glow: Float32Array, glowIndices: Uint32Array }} mesh
 * @param {number} count the columns, in the order of their states
 */
export function setColumns(c, mesh, count) {
  const { THREE } = c;
  const n = Math.max(1, count);
  if (n !== c.count) {
    c.shared.tState.value.dispose();
    c.shared.tState.value = textureOf(THREE, n);
    c.shared.uN.value = n;
    c.count = n;
  }
  const [solid, glass, glow] = c.meshes;
  solid.geometry.dispose();
  glow.geometry.dispose();
  solid.geometry = geometryOf(THREE, mesh.vertices, mesh.indices);
  glass.geometry = solid.geometry;
  glow.geometry = geometryOf(THREE, mesh.glow, mesh.glowIndices);
  solid.visible = glass.visible = mesh.vertices.length > 0;
  glow.visible = mesh.glow.length > 0;
}

/**
 * @param {any} c
 * @param {Float32Array} states two rows of four values per column, see columnStates
 */
export function setStates(c, states) {
  const data = c.shared.tState.value.image.data;
  if (data.length !== states.length) return;
  data.set(states);
  c.shared.tState.value.needsUpdate = true;
}

/**
 * @param {any} c
 * @param {number} uAt the height of the instant looked at
 * @param {number} uDist the distance of the camera
 * @param {number} uOff the height between the build's present and the present now
 */
export function setInstant(c, uAt, uDist, uOff) {
  c.shared.uAt.value = uAt;
  c.shared.uOff.value = uOff;
  c.solid.uniforms.uDist.value = uDist;
  c.glass.uniforms.uDist.value = uDist;
}

/**
 * @param {any} c
 */
export function disposeColumns(c) {
  for (const m of c.meshes) m.geometry.dispose();
  c.solid.dispose();
  c.glass.dispose();
  c.glow.dispose();
  c.shared.tState.value.dispose();
  c.group.clear();
}
