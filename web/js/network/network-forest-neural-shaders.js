// @ts-check

import { rgbOfHex } from './network-forest-columns-pure.js';

export const NEURON_VERTEX = `
attribute vec3 aColor;
attribute float aActivity;
attribute float aColIdx;
attribute float aTimeY;
attribute float aSeed;
attribute float aSeam;
uniform float uAt;
uniform float uOff;
uniform float uN;
uniform sampler2D tState;
varying vec3 vColor;
varying vec3 vNormalV;
varying vec3 vViewPos;
varying float vAct;
varying float vState;
varying float vLit;
varying float vSeed;
varying float vSeam;
varying float vWorldY;

void main() {
  vec4 s = texture2D(tState, vec2((aColIdx + 0.5) / uN, 0.25));
  float st = floor(s.r + 0.5);
  float keep = st < 4.5 ? 1.0 : 0.0;
  vec3 pos = vec3(position.x, position.y + uOff, position.z);
  vColor = aColor;
  vAct = aActivity;
  vState = st;
  vLit = s.a;
  vSeed = aSeed;
  vSeam = aSeam;
  vWorldY = pos.y;
  vec4 mv = viewMatrix * modelMatrix * vec4(pos, 1.0);
  vViewPos = -mv.xyz;
  vNormalV = normalize(normalMatrix * normal);
  gl_Position = keep > 0.5 ? projectionMatrix * mv : vec4(2.0, 2.0, 2.0, 1.0);
}`;

export const NEURON_FRAGMENT = `
uniform float uAt;
uniform float uTime;
uniform float uLight;
uniform float uFocus;
uniform float uFilter;
uniform float uRestAlpha;
uniform float uHoverDim;
uniform float uOverexpose;
varying vec3 vColor;
varying vec3 vNormalV;
varying vec3 vViewPos;
varying float vAct;
varying float vState;
varying float vLit;
varying float vSeed;
varying float vSeam;
varying float vWorldY;

void main() {
  if (vWorldY > uAt + 0.05) discard;
  float depthY = max(0.0, uAt - vWorldY);
  vec3 N = normalize(vNormalV);
  vec3 V = normalize(vViewPos);
  float ndv = clamp(abs(dot(N, V)), 0.0, 1.0);
  float fresnel = pow(1.0 - ndv, 2.15);
  float core = pow(ndv, 2.35);
  float depthFade = mix(0.26, 1.0, exp(-depthY * 0.00046));

  float pulse = 0.0;
  if (vState < 0.5) {
    pulse = pow(0.5 + 0.5 * sin(depthY * 0.020 + uTime * 2.4 + vSeed * 8.0), 2.5) * 0.52;
  }

  float seamBand = smoothstep(0.35, 0.88, vSeam);
  float actBoost = clamp(vAct * uOverexpose + pulse * 0.28, 0.0, 1.25);
  float overexpose = smoothstep(0.44, 0.94, actBoost);
  float stateScale = vState < 0.5 ? 1.0 : (vState < 1.5 ? 0.72 : (vState < 3.5 ? uRestAlpha + 0.14 : uRestAlpha));
  float focusMix = max(uFocus, uFilter);
  float dim = mix(1.0, mix(uHoverDim, 1.28, vLit), focusMix);

  if (uLight > 0.5) {
    vec3 deepInk = vColor * 0.48;
    vec3 col = mix(vColor, deepInk, clamp(overexpose * 0.70 + fresnel * 0.34, 0.0, 1.0));
    col = mix(col, vColor * 0.22, seamBand * 0.88);
    float alpha = (0.12 + 0.68 * vAct + 0.38 * fresnel) * stateScale * depthFade * dim;
    alpha = max(alpha, seamBand * 0.92 * depthFade * dim);
    gl_FragColor = vec4(col, clamp(alpha, 0.0, 0.90));
  } else {
    vec3 hotCore = mix(vColor, vec3(1.0, 0.98, 0.94), clamp(overexpose * 0.64, 0.0, 0.86));
    vec3 col = mix(vColor * (0.48 + 0.94 * fresnel), hotCore, core * (0.52 + 0.44 * overexpose));
    col += vColor * (pulse * 0.40);
    col = mix(col, vec3(1.0, 0.98, 0.94), seamBand * 0.92);
    float alpha = (0.11 + 0.54 * pow(vAct, 1.24) + 0.38 * fresnel * max(vAct, 0.38) + 0.18 * pulse) * stateScale * depthFade * dim;
    alpha = max(alpha, seamBand * 0.94 * depthFade * dim);
    gl_FragColor = vec4(col * mix(1.0, 1.20, vLit * uFocus), clamp(alpha, 0.0, 0.94));
  }
}`;

export const OVERLAY_VERTEX = `
attribute vec4 iA;
attribute vec4 iB;
attribute vec4 iC;
attribute vec4 iM;
attribute vec2 iF;
uniform vec2 uRes;
uniform float uAt;
uniform float uOff;
uniform float uTime;
varying vec4 vColor;
varying float vS;
varying float vHalf;
varying float vGold;

void main() {
  float kind = iM.x;
  float gold = iM.w;
  float al = iC.a;
  vec3 pA = iA.xyz;
  vec3 pB = iB.xyz;

  if (kind > 0.5 && kind < 1.5) {
    float y0 = iM.y + uOff;
    float y1 = iM.z + uOff;
    if (uAt < y0 - 0.5 || uAt >= y1) { gl_Position = vec4(2.0, 2.0, 2.0, 1.0); return; }
    pA.y += uAt;
    pB.y += uAt;
  } else {
    float wy = iB.w + uOff;
    if (wy > uAt + 4.0) { gl_Position = vec4(2.0, 2.0, 2.0, 1.0); return; }
    pA.y += uOff;
    pB.y += uOff;
    if (kind < 0.5) {
      float age = max(0.0, uAt - wy);
      float minFade = gold > 0.5 ? 0.62 : 0.48;
      float decay = gold > 0.5 ? 0.00042 : 0.00058;
      al *= mix(minFade, 1.0, exp(-age * decay));
    }
  }

  al *= mix(iF.x, iF.y, position.x);
  if (al < 0.01) { gl_Position = vec4(2.0, 2.0, 2.0, 1.0); return; }

  vec4 va = viewMatrix * modelMatrix * vec4(pA, 1.0);
  vec4 vb = viewMatrix * modelMatrix * vec4(pB, 1.0);
  float nearZ = -9.0;
  if (va.z > nearZ && vb.z > nearZ) { gl_Position = vec4(2.0, 2.0, 2.0, 1.0); return; }
  if (va.z > nearZ) va = mix(vb, va, (vb.z - nearZ) / (vb.z - va.z));
  else if (vb.z > nearZ) vb = mix(va, vb, (va.z - nearZ) / (va.z - vb.z));

  vec4 ca = projectionMatrix * va;
  vec4 cb = projectionMatrix * vb;
  vec2 halfRes = max(uRes * 0.5, vec2(1.0));
  vec2 sa = (ca.xy / ca.w) * halfRes;
  vec2 sb = (cb.xy / cb.w) * halfRes;
  vec2 dir = sb - sa;
  float len = length(dir);
  dir = len > 1e-4 ? dir / len : vec2(1.0, 0.0);
  vec2 perp = vec2(-dir.y, dir.x);

  float halfW = iA.w * 0.5;
  float haloPad = gold > 0.5 ? (halfW * 2.1 + 1.8) : (halfW * 1.5 + 1.1);
  vec4 clip = position.x < 0.5 ? ca : cb;
  clip.xy += (perp * position.y * haloPad / halfRes) * clip.w;
  gl_Position = clip;
  vS = position.y * haloPad;
  vHalf = halfW;
  vGold = gold;
  float shimmer = gold > 0.5 ? (0.94 + 0.06 * sin(uTime * 1.8 + (pA.x + pA.z) * 0.004)) : 1.0;
  vColor = vec4(iC.rgb, al * shimmer);
}`;

export const OVERLAY_FRAGMENT = `
uniform float uLight;
varying vec4 vColor;
varying float vS;
varying float vHalf;
varying float vGold;

void main() {
  float d = abs(vS);
  float core = 1.0 - smoothstep(max(0.0, vHalf - 0.65), vHalf + 0.65, d);
  float haloSpan = vGold > 0.5 ? (vHalf * 2.1 + 1.8) : (vHalf * 1.5 + 1.1);
  float halo = pow(max(0.0, 1.0 - d / max(haloSpan, 0.1)), 2.2) * (vGold > 0.5 ? (uLight > 0.5 ? 0.22 : 0.44) : 0.18);
  float a = max(core, halo) * vColor.a;
  if (a < 0.008) discard;
  vec3 col = vColor.rgb;
  if (uLight > 0.5) {
    col = vGold > 0.5 ? mix(col, col * 0.78, core * 0.45) : col * 0.78;
  } else if (vGold > 0.5) {
    col = mix(col, vec3(1.0, 0.96, 0.80), core * 0.38);
  }
  gl_FragColor = vec4(col, clamp(a, 0.0, 0.96));
}`;

export const CROWN_VERTEX = `
attribute vec4 iPosSize;
attribute vec4 iColAlpha;
varying vec2 vUv;
varying vec4 vCol;
void main() {
  vUv = position.xy * 0.5 + 0.5;
  vCol = iColAlpha;
  vec4 mv = viewMatrix * modelMatrix * vec4(iPosSize.xyz, 1.0);
  mv.xy += position.xy * (iPosSize.w * 0.5);
  gl_Position = projectionMatrix * mv;
}`;

export const CROWN_FRAGMENT = `
uniform sampler2D uMap;
varying vec2 vUv;
varying vec4 vCol;
void main() {
  vec4 tex = texture2D(uMap, vUv);
  float a = tex.a * vCol.a;
  if (a < 0.006) discard;
  gl_FragColor = vec4(vCol.rgb * tex.rgb, a);
}`;

export const HUMAN_ORB_VERTEX = `
varying vec3 vNormalV;
varying vec3 vViewPos;
void main() {
  vec4 mv = viewMatrix * modelMatrix * vec4(position, 1.0);
  vViewPos = -mv.xyz;
  vNormalV = normalize(normalMatrix * normal);
  gl_Position = projectionMatrix * mv;
}`;

export const HUMAN_ORB_FRAGMENT = `
uniform vec3 uGold;
uniform float uLight;
uniform float uDim;
uniform float uTime;
varying vec3 vNormalV;
varying vec3 vViewPos;
void main() {
  vec3 N = normalize(vNormalV);
  vec3 V = normalize(vViewPos);
  float ndv = clamp(abs(dot(N, V)), 0.0, 1.0);
  float pulse = 0.94 + 0.06 * sin(uTime * 2.1);
  if (uLight > 0.5) {
    vec3 rim = uGold * 0.68;
    vec3 spec = mix(uGold, vec3(1.0, 0.95, 0.76), 0.58);
    vec3 col = mix(rim, spec, pow(ndv, 1.35));
    gl_FragColor = vec4(col, clamp(0.96 * uDim, 0.0, 1.0));
  } else {
    vec3 core = mix(uGold, vec3(1.0, 0.98, 0.86), pow(ndv, 1.65) * 0.72);
    vec3 col = mix(uGold * 0.78, core, 0.35 + 0.65 * ndv) * pulse;
    gl_FragColor = vec4(col, clamp(0.98 * uDim, 0.0, 1.0));
  }
}`;

export const HUMAN_HALO_VERTEX = `
uniform vec3 uHumanPos;
uniform float uSize;
varying vec2 vUv;
void main() {
  vUv = position.xy * 0.5 + 0.5;
  vec4 mv = viewMatrix * modelMatrix * vec4(uHumanPos, 1.0);
  mv.xy += position.xy * (uSize * 0.5);
  gl_Position = projectionMatrix * mv;
}`;

export const HUMAN_HALO_FRAGMENT = `
uniform sampler2D uMap;
uniform vec3 uGold;
uniform float uLight;
uniform float uDim;
uniform float uTime;
varying vec2 vUv;
void main() {
  vec4 tex = texture2D(uMap, vUv);
  float pulse = 0.92 + 0.08 * sin(uTime * 2.1);
  float baseA = uLight > 0.5 ? 0.24 : 0.60;
  float a = tex.a * baseA * uDim * pulse;
  if (a < 0.006) discard;
  gl_FragColor = vec4(uGold, clamp(a, 0.0, 0.92));
}`;

export const HUMAN_SPINE_VERTEX = `
uniform vec2 uHumanXZ;
uniform float uAt;
uniform float uOff;
uniform float uSpineBot;
varying float vWorldY;
void main() {
  float bot = uSpineBot + uOff;
  float top = uAt + 12.0;
  if (top <= bot + 2.0) { gl_Position = vec4(2.0, 2.0, 2.0, 1.0); vWorldY = top; return; }
  float wy = mix(bot, top, position.y + 0.5);
  vWorldY = wy;
  vec3 pos = vec3(uHumanXZ.x + position.x, wy, uHumanXZ.y + position.z);
  gl_Position = projectionMatrix * viewMatrix * modelMatrix * vec4(pos, 1.0);
}`;

export const HUMAN_SPINE_FRAGMENT = `
uniform vec3 uGold;
uniform float uAt;
uniform float uLight;
uniform float uDim;
varying float vWorldY;
void main() {
  float depthY = max(0.0, (uAt + 12.0) - vWorldY);
  float fade = mix(0.22, 1.0, exp(-depthY * 0.00055));
  float a = (uLight > 0.5 ? 0.34 : 0.30) * fade * uDim;
  if (a < 0.01) discard;
  vec3 col = uLight > 0.5 ? uGold * 0.85 : mix(uGold, vec3(1.0, 0.95, 0.78), 0.25);
  gl_FragColor = vec4(col, clamp(a, 0.0, 0.75));
}`;

/** @param {boolean} light @returns {{ skyTop: [number, number, number], skyBottom: [number, number, number], skyGlow: [number, number, number], gold: [number, number, number], mint: [number, number, number], cyan: [number, number, number], trace: [number, number, number], silver: [number, number, number] }} */
export function readNeuralPalette(light) {
  const style = typeof getComputedStyle === 'function' ? getComputedStyle(document.documentElement) : null;
  const read = (/** @type {string} */ name, /** @type {[number, number, number]} */ fallback) => {
    const raw = style?.getPropertyValue(name).trim() || '';
    return rgbOfHex(raw) || fallback;
  };
  return {
    skyTop: read('--view-sky-top', light ? [0.98, 0.976, 0.96] : [0.039, 0.078, 0.18]),
    skyBottom: read('--view-sky-bottom', light ? [0.906, 0.894, 0.855] : [0.008, 0.016, 0.043]),
    skyGlow: read('--view-sky-glow', light ? [0.85, 0.89, 0.96] : [0.067, 0.133, 0.29]),
    gold: read(light ? '--view-human' : '--view-scene-gold', light ? [0.71, 0.47, 0.0] : [1.0, 0.8, 0.36]),
    mint: read('--view-scene-mint', light ? [0.18, 0.49, 0.42] : [0.66, 0.98, 0.86]),
    cyan: read('--scene-fil-actif', light ? [0.04, 0.52, 0.72] : [0.25, 0.85, 1.0]),
    trace: read('--view-scene-trace', light ? [0.22, 0.43, 0.35] : [0.70, 0.96, 0.92]),
    silver: read('--view-name-text', light ? [0.18, 0.26, 0.34] : [0.84, 0.90, 0.96]),
  };
}

/** @param {any} THREE @param {number} [size] @returns {any} */
export function createRadialGlowTexture(THREE, size = 96) {
  const data = new Uint8Array(size * size * 4);
  const half = size * 0.5;
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      const d = Math.hypot((x + 0.5 - half) / half, (y + 0.5 - half) / half);
      const falloff = d >= 1 ? 0 : Math.pow(1 - d, 2.35);
      const i = (y * size + x) * 4;
      data[i] = 255;
      data[i + 1] = 255;
      data[i + 2] = 255;
      data[i + 3] = Math.round(falloff * 255);
    }
  }
  const tex = new THREE.DataTexture(data, size, size, THREE.RGBAFormat);
  tex.minFilter = THREE.LinearFilter;
  tex.magFilter = THREE.LinearFilter;
  tex.needsUpdate = true;
  return tex;
}

/** @param {any} THREE @param {boolean} light @param {ReturnType<typeof readNeuralPalette>} pal @returns {any} */
export function makeNeuralBackdrop(THREE, light, pal) {
  const vec = (/** @type {[number, number, number]} */ c) => new THREE.Color(c[0], c[1], c[2]);
  const mat = new THREE.ShaderMaterial({
    depthTest: false,
    depthWrite: false,
    uniforms: {
      uTop: { value: vec(pal.skyTop) },
      uBottom: { value: vec(pal.skyBottom) },
      uAccentGlow: { value: vec(pal.skyGlow) },
      uLight: { value: light ? 1.0 : 0.0 },
    },
    vertexShader: 'varying vec2 vUv; void main(){ vUv = uv; gl_Position = vec4(position.xy, 0.9999, 1.0); }',
    fragmentShader: `
      uniform vec3 uTop; uniform vec3 uBottom; uniform vec3 uAccentGlow; uniform float uLight;
      varying vec2 vUv;
      void main() {
        float y = clamp(vUv.y, 0.0, 1.0);
        float canopyBand = exp(-pow((y - 0.68) * 3.4, 2.0));
        vec3 base = mix(uBottom, uTop, smoothstep(0.05, 0.88, y));
        vec3 col = mix(base, uAccentGlow, canopyBand * (uLight > 0.5 ? 0.24 : 0.48));
        float vig = dot(vUv - 0.5, vUv - 0.5);
        col = mix(col, uBottom, clamp(vig * (uLight > 0.5 ? 0.12 : 0.42), 0.0, 0.42));
        gl_FragColor = vec4(col, 1.0);
      }`,
  });
  const geo = new THREE.PlaneGeometry(2, 2);
  const mesh = new THREE.Mesh(geo, mat);
  mesh.frustumCulled = false;
  mesh.renderOrder = -100;
  const scene = new THREE.Scene();
  scene.add(mesh);
  const camera = new THREE.OrthographicCamera(-1, 1, 1, -1, 0, 1);
  return {
    scene, camera, mesh, geo, mat,
    dispose() { geo.dispose(); mat.dispose(); },
  };
}
