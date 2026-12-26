// @ts-check

import { CLEARING_RING_UV, FOREST_STYLE, clearingLayout } from './network-forest-neural-pure.js';
import {
  CROWN_FRAGMENT, CROWN_VERTEX, HUMAN_HALO_FRAGMENT, HUMAN_HALO_VERTEX, HUMAN_ORB_FRAGMENT, HUMAN_ORB_VERTEX,
  HUMAN_SPINE_FRAGMENT, HUMAN_SPINE_VERTEX, NEURON_FRAGMENT, NEURON_VERTEX, OVERLAY_FRAGMENT, OVERLAY_VERTEX,
  createRadialGlowTexture, makeNeuralBackdrop, readNeuralPalette,
} from './network-forest-neural-shaders.js';

/** @typedef {import('./network-forest-neural-pure.js').BirthArc} BirthArc */
/** @typedef {import('./network-forest-neural-pure.js').RelayMarker} RelayMarker */
/** @typedef {import('./network-forest-neural-pure.js').Place} Place */

const HUMAN_ORB_RADIUS = 26;
const HUMAN_ORB_LIFT = 12;

/** @param {any} THREE @param {number} count @returns {any} */
function makeStateTexture(THREE, count) {
  const tex = new THREE.DataTexture(new Float32Array(8 * count), count, 2, THREE.RGBAFormat, THREE.FloatType);
  tex.minFilter = THREE.NearestFilter;
  tex.magFilter = THREE.NearestFilter;
  tex.needsUpdate = true;
  return tex;
}

/** @param {any} THREE @param {number} capacity @returns {any} */
function makeOverlayGeometry(THREE, capacity) {
  const n = Math.max(1, capacity);
  const g = new THREE.InstancedBufferGeometry();
  g.setAttribute('position', new THREE.Float32BufferAttribute([0, -1, 0, 1, -1, 0, 1, 1, 0, 0, 1, 0], 3));
  g.setIndex([0, 1, 2, 0, 2, 3]);
  const iA = new Float32Array(n * 4);
  const iB = new Float32Array(n * 4);
  const iC = new Float32Array(n * 4);
  const iM = new Float32Array(n * 4);
  const iF = new Float32Array(n * 2);
  g.setAttribute('iA', new THREE.InstancedBufferAttribute(iA, 4));
  g.setAttribute('iB', new THREE.InstancedBufferAttribute(iB, 4));
  g.setAttribute('iC', new THREE.InstancedBufferAttribute(iC, 4));
  g.setAttribute('iM', new THREE.InstancedBufferAttribute(iM, 4));
  g.setAttribute('iF', new THREE.InstancedBufferAttribute(iF, 2));
  g.userData.arrays = { iA, iB, iC, iM, iF };
  g.userData.capacity = n;
  g.instanceCount = 0;
  return g;
}

/** @param {any} THREE @param {number} capacity @returns {any} */
function makeCrownGeometry(THREE, capacity) {
  const n = Math.max(1, capacity);
  const g = new THREE.InstancedBufferGeometry();
  g.setAttribute('position', new THREE.Float32BufferAttribute([-1, -1, 0, 1, -1, 0, 1, 1, 0, -1, 1, 0], 3));
  g.setIndex([0, 1, 2, 0, 2, 3]);
  const iPosSize = new Float32Array(n * 4);
  const iColAlpha = new Float32Array(n * 4);
  const aPos = new THREE.InstancedBufferAttribute(iPosSize, 4);
  const aCol = new THREE.InstancedBufferAttribute(iColAlpha, 4);
  aPos.setUsage?.(THREE.DynamicDrawUsage);
  aCol.setUsage?.(THREE.DynamicDrawUsage);
  g.setAttribute('iPosSize', aPos);
  g.setAttribute('iColAlpha', aCol);
  g.userData.arrays = { iPosSize, iColAlpha };
  g.userData.capacity = n;
  g.instanceCount = 0;
  return g;
}

/** @param {any} THREE @param {boolean} light @param {any} shared @param {any} glowTex @param {[number, number, number]} goldRgb @returns {any} */
function makeHumanBeacon(THREE, light, shared, glowTex, goldRgb) {
  const group = new THREE.Group();
  group.visible = false;
  const goldVec = new THREE.Color(goldRgb[0], goldRgb[1], goldRgb[2]);
  const uniforms = {
    uGold: { value: goldVec },
    uLight: shared.uLight,
    uTime: shared.uTime,
    uAt: shared.uAt,
    uOff: shared.uOff,
    uDim: { value: 1.0 },
    uHumanPos: { value: new THREE.Vector3(0, HUMAN_ORB_LIFT, 0) },
    uHumanXZ: { value: new THREE.Vector2(0, 0) },
    uSpineBot: { value: 0 },
    uSize: { value: light ? 96 : 136 },
    uMap: { value: glowTex },
  };
  const spineGeo = new THREE.CylinderGeometry(3.4, 3.4, 1, 10, 1, true);
  const spineMat = new THREE.ShaderMaterial({
    uniforms, vertexShader: HUMAN_SPINE_VERTEX, fragmentShader: HUMAN_SPINE_FRAGMENT,
    transparent: true, depthWrite: false, side: THREE.DoubleSide,
    blending: light ? THREE.NormalBlending : THREE.AdditiveBlending,
  });
  const spineMesh = new THREE.Mesh(spineGeo, spineMat);
  spineMesh.frustumCulled = false;
  spineMesh.renderOrder = 4.2;

  const haloGeo = new THREE.PlaneGeometry(2, 2);
  const haloMat = new THREE.ShaderMaterial({
    uniforms, vertexShader: HUMAN_HALO_VERTEX, fragmentShader: HUMAN_HALO_FRAGMENT,
    transparent: true, depthWrite: false, side: THREE.DoubleSide,
    blending: light ? THREE.NormalBlending : THREE.AdditiveBlending,
  });
  const haloMesh = new THREE.Mesh(haloGeo, haloMat);
  haloMesh.frustumCulled = false;
  haloMesh.renderOrder = 6.3;

  const orbGeo = new THREE.SphereGeometry(HUMAN_ORB_RADIUS, 24, 18);
  const orbMat = new THREE.ShaderMaterial({
    uniforms, vertexShader: HUMAN_ORB_VERTEX, fragmentShader: HUMAN_ORB_FRAGMENT,
    transparent: true, depthWrite: true,
    blending: THREE.NormalBlending,
  });
  const orbMesh = new THREE.Mesh(orbGeo, orbMat);
  orbMesh.frustumCulled = false;
  orbMesh.renderOrder = 6.5;

  group.add(spineMesh, haloMesh, orbMesh);
  return { group, uniforms, spineMesh, haloMesh, orbMesh, place: { x: 0, z: 0 } };
}

/** @param {any} THREE @param {boolean} light @returns {any} */
export function makeNeuralForest(THREE, light) {
  const pal = readNeuralPalette(light);
  const backdrop = makeNeuralBackdrop(THREE, light, pal);
  const glowTex = createRadialGlowTexture(THREE, 96);
  const group = new THREE.Group();

  const shared = {
    uAt: { value: 0 }, uOff: { value: 0 }, uN: { value: 1 }, uTime: { value: 1.4 },
    uLight: { value: light ? 1.0 : 0.0 }, uFocus: { value: 0 }, uFilter: { value: 0 },
    uRes: { value: new THREE.Vector2(1280, 720) },
    uRestAlpha: { value: FOREST_STYLE.restAlpha }, uHoverDim: { value: FOREST_STYLE.hoverDim },
    uOverexpose: { value: FOREST_STYLE.overexposeBoost },
    tState: { value: makeStateTexture(THREE, 1) },
  };
  const trunkMat = new THREE.ShaderMaterial({
    uniforms: shared, vertexShader: NEURON_VERTEX, fragmentShader: NEURON_FRAGMENT,
    transparent: true, depthWrite: false, side: THREE.DoubleSide,
    blending: light ? THREE.NormalBlending : THREE.AdditiveBlending,
  });
  const trunkMesh = new THREE.Mesh(new THREE.BufferGeometry(), trunkMat);
  trunkMesh.frustumCulled = false;
  trunkMesh.renderOrder = 3;
  group.add(trunkMesh);

  const overlayMat = new THREE.ShaderMaterial({
    uniforms: {
      uAt: shared.uAt, uOff: shared.uOff, uTime: shared.uTime, uLight: shared.uLight, uRes: shared.uRes,
    },
    vertexShader: OVERLAY_VERTEX, fragmentShader: OVERLAY_FRAGMENT,
    transparent: true, depthWrite: false, side: THREE.DoubleSide,
    blending: light ? THREE.NormalBlending : THREE.AdditiveBlending,
  });
  const overlayMesh = new THREE.Mesh(makeOverlayGeometry(THREE, 1), overlayMat);
  overlayMesh.frustumCulled = false;
  overlayMesh.renderOrder = 4.6;
  overlayMesh.visible = false;
  group.add(overlayMesh);

  const crownMat = new THREE.ShaderMaterial({
    uniforms: { uMap: { value: glowTex } },
    vertexShader: CROWN_VERTEX, fragmentShader: CROWN_FRAGMENT,
    transparent: true, depthWrite: false, side: THREE.DoubleSide,
    blending: light ? THREE.NormalBlending : THREE.AdditiveBlending,
  });
  const crownMesh = new THREE.Mesh(makeCrownGeometry(THREE, 64), crownMat);
  crownMesh.frustumCulled = false;
  crownMesh.renderOrder = 6.2;
  crownMesh.visible = false;
  group.add(crownMesh);

  const human = makeHumanBeacon(THREE, light, shared, glowTex, pal.gold);
  group.add(human.group);

  const clearingsGroup = new THREE.Group();
  group.add(clearingsGroup);

  return {
    THREE, light, palette: pal, backdrop, glowTex, group, shared, trunkMat, trunkMesh,
    overlayMat, overlayMesh, crownMat, crownMesh, human, clearingsGroup,
    birthArcs: /** @type {BirthArc[]} */ ([]),
    relayMarkers: /** @type {RelayMarker[]} */ ([]),
    count: 1,
    overlayBuilds: 0,
  };
}

/** @param {any} nf @param {ReturnType<import('./network-forest-neural-pure.js').buildNeuralTrunksMesh>} meshData @param {number} columnCount */
export function setNeuralTrunks(nf, meshData, columnCount) {
  const { THREE } = nf;
  const n = Math.max(1, columnCount);
  if (n !== nf.count) {
    nf.shared.tState.value.dispose();
    nf.shared.tState.value = makeStateTexture(THREE, n);
    nf.shared.uN.value = n;
    nf.count = n;
  }
  const geo = new THREE.BufferGeometry();
  geo.setAttribute('position', new THREE.Float32BufferAttribute(meshData.positions, 3));
  geo.setAttribute('normal', new THREE.Float32BufferAttribute(meshData.normals, 3));
  geo.setAttribute('aColor', new THREE.Float32BufferAttribute(meshData.colors, 3));
  geo.setAttribute('aActivity', new THREE.Float32BufferAttribute(meshData.activities, 1));
  geo.setAttribute('aColIdx', new THREE.Float32BufferAttribute(meshData.colIndices, 1));
  geo.setAttribute('aTimeY', new THREE.Float32BufferAttribute(meshData.timeYs, 1));
  geo.setAttribute('aSeed', new THREE.Float32BufferAttribute(meshData.seeds, 1));
  geo.setAttribute('aSeam', new THREE.Float32BufferAttribute(meshData.seams, 1));
  geo.setIndex(new THREE.BufferAttribute(meshData.indices, 1));
  nf.trunkMesh.geometry.dispose();
  nf.trunkMesh.geometry = geo;
  nf.trunkMesh.visible = meshData.positions.length > 0;
  nf.birthArcs = meshData.birthArcs;
  nf.relayMarkers = meshData.relayMarkers;
}

/** @param {any} nf @param {Float32Array} states */
export function setNeuralStates(nf, states) {
  const data = nf.shared.tState.value.image.data;
  if (data.length !== states.length) return;
  data.set(states);
  nf.shared.tState.value.needsUpdate = true;
}

/** @param {any} nf @param {{ place: Place, visible: boolean, spineBotY: number }} cfg */
export function setNeuralHuman(nf, cfg) {
  const h = nf.human;
  if (!h) return;
  h.place = cfg.place;
  h.group.visible = !!cfg.visible;
  h.uniforms.uHumanXZ.value.set(cfg.place.x, cfg.place.z);
  h.uniforms.uSpineBot.value = cfg.spineBotY;
  const y = nf.shared.uAt.value + HUMAN_ORB_LIFT;
  h.uniforms.uHumanPos.value.set(cfg.place.x, y, cfg.place.z);
  h.orbMesh.position?.set?.(cfg.place.x, y, cfg.place.z);
}

/** @param {any} nf @param {{ repo: string, x: number, z: number, R: number, rgb: [number, number, number] }[]} islands @param {number} atY */
export function setNeuralClearings(nf, islands, atY) {
  const { THREE } = nf;
  const existing = Array.isArray(nf.clearingsGroup.children) ? [...nf.clearingsGroup.children] : [];
  for (const child of existing) {
    child.geometry?.dispose?.();
    child.material?.dispose?.();
    nf.clearingsGroup.remove(child);
  }
  for (const isl of islands) {
    const { planeHalf, ringSharp } = clearingLayout(isl.R);
    const geo = new THREE.PlaneGeometry(planeHalf * 2, planeHalf * 2);
    geo.rotateX?.(-Math.PI / 2);
    const mat = new THREE.ShaderMaterial({
      transparent: true, depthWrite: false, side: THREE.DoubleSide,
      blending: nf.light ? THREE.NormalBlending : THREE.AdditiveBlending,
      uniforms: {
        uColor: { value: new THREE.Color(isl.rgb[0], isl.rgb[1], isl.rgb[2]) },
        uLight: { value: nf.light ? 1.0 : 0.0 },
        uRingSharp: { value: ringSharp },
      },
      vertexShader: 'varying vec2 vUv; void main(){ vUv = uv; gl_Position = projectionMatrix * modelViewMatrix * vec4(position, 1.0); }',
      fragmentShader: `
        uniform vec3 uColor; uniform float uLight; uniform float uRingSharp; varying vec2 vUv;
        void main() {
          vec2 p = vUv * 2.0 - 1.0;
          float r = length(p);
          if (r > 1.0) discard;
          float aura = exp(-r * r * 3.8) * (uLight > 0.5 ? 0.04 : 0.075);
          float ring = exp(-pow((r - ${CLEARING_RING_UV.toFixed(2)}) * uRingSharp, 2.0)) * (uLight > 0.5 ? 0.28 : 0.32);
          gl_FragColor = vec4(uColor, (aura + ring) * smoothstep(1.0, 0.93, r));
        }`,
    });
    const m = new THREE.Mesh(geo, mat);
    m.position?.set?.(isl.x, atY - 6, isl.z);
    m.renderOrder = 1;
    nf.clearingsGroup.add(m);
  }
}

/** @param {any} nf @param {ReturnType<import('./network-forest-neural-canopy-pure.js').buildForestOverlays>} overlays */
export function setNeuralOverlays(nf, overlays) {
  const segs = overlays.segments;
  nf.overlayBuilds += 1;
  let geo = nf.overlayMesh.geometry;
  if (!geo.userData.arrays || segs.length > (geo.userData.capacity || 0)) {
    geo.dispose();
    geo = makeOverlayGeometry(nf.THREE, Math.max(64, segs.length));
    nf.overlayMesh.geometry = geo;
  }
  const { iA, iB, iC, iM, iF } = geo.userData.arrays;
  for (let i = 0; i < segs.length; i++) {
    const s = segs[i], j = i * 4, f = i * 2;
    iA[j] = s.a[0]; iA[j + 1] = s.a[1]; iA[j + 2] = s.a[2]; iA[j + 3] = s.w;
    iB[j] = s.b[0]; iB[j + 1] = s.b[1]; iB[j + 2] = s.b[2]; iB[j + 3] = s.yRef;
    iC[j] = s.c[0]; iC[j + 1] = s.c[1]; iC[j + 2] = s.c[2]; iC[j + 3] = s.o;
    iM[j] = s.kind; iM[j + 1] = s.yOpen; iM[j + 2] = s.yClose; iM[j + 3] = s.gold;
    iF[f] = s.fadeA; iF[f + 1] = s.fadeB;
  }
  geo.getAttribute('iA').needsUpdate = true;
  geo.getAttribute('iB').needsUpdate = true;
  geo.getAttribute('iC').needsUpdate = true;
  geo.getAttribute('iM').needsUpdate = true;
  geo.getAttribute('iF').needsUpdate = true;
  geo.instanceCount = segs.length;
  nf.overlayMesh.visible = segs.length > 0;
}

/** @param {any} nf @param {{ x: number, y: number, z: number, r: number, g: number, b: number, lit: number }[]} tips @param {number} count @param {number} focus */
export function updateNeuralCrowns(nf, tips, count, focus) {
  let geo = nf.crownMesh.geometry;
  if (!geo.userData.arrays || count > (geo.userData.capacity || 0)) {
    geo.dispose();
    geo = makeCrownGeometry(nf.THREE, Math.max(64, count * 2));
    nf.crownMesh.geometry = geo;
  }
  const { iPosSize, iColAlpha } = geo.userData.arrays;
  const size = nf.light ? 115 : 155;
  const baseOpacity = nf.light ? 0.24 : 0.54;
  for (let i = 0; i < count; i++) {
    const tip = tips[i], j = i * 4;
    const dim = focus > 0 ? (tip.lit > 0 ? 1.0 : 0.10) : 1.0;
    iPosSize[j] = tip.x; iPosSize[j + 1] = tip.y + 4; iPosSize[j + 2] = tip.z; iPosSize[j + 3] = size;
    iColAlpha[j] = tip.r; iColAlpha[j + 1] = tip.g; iColAlpha[j + 2] = tip.b; iColAlpha[j + 3] = baseOpacity * dim;
  }
  geo.getAttribute('iPosSize').needsUpdate = true;
  geo.getAttribute('iColAlpha').needsUpdate = true;
  geo.instanceCount = count;
  nf.crownMesh.visible = count > 0;
}

/** @param {any} nf @param {{ atY: number, yOff: number, focus: number, filter: number, timeSec: number, width?: number, height?: number, humanDim?: number }} frame */
export function frameNeuralForest(nf, frame) {
  nf.shared.uAt.value = frame.atY;
  nf.shared.uOff.value = frame.yOff;
  nf.shared.uFocus.value = frame.focus;
  nf.shared.uFilter.value = frame.filter;
  nf.shared.uTime.value = frame.timeSec;
  if (frame.width && frame.height) nf.shared.uRes.value.set(frame.width, frame.height);
  if (nf.human) {
    const y = frame.atY + HUMAN_ORB_LIFT;
    nf.human.uniforms.uHumanPos.value.set(nf.human.place.x, y, nf.human.place.z);
    nf.human.uniforms.uDim.value = frame.humanDim ?? 1.0;
    nf.human.orbMesh.position?.set?.(nf.human.place.x, y, nf.human.place.z);
  }
  if (Array.isArray(nf.clearingsGroup.children)) {
    for (const ch of nf.clearingsGroup.children) if (ch.position) ch.position.y = frame.atY - 6;
  }
}

/** @param {any} nf */
export function disposeNeuralForest(nf) {
  nf.backdrop.dispose();
  nf.glowTex.dispose();
  nf.trunkMesh.geometry.dispose();
  nf.trunkMat.dispose();
  nf.overlayMesh.geometry.dispose();
  nf.overlayMat.dispose();
  nf.crownMesh.geometry.dispose();
  nf.crownMat.dispose();
  if (nf.human) {
    nf.human.spineMesh.geometry.dispose();
    nf.human.spineMesh.material.dispose();
    nf.human.haloMesh.geometry.dispose();
    nf.human.haloMesh.material.dispose();
    nf.human.orbMesh.geometry.dispose();
    nf.human.orbMesh.material.dispose();
  }
  nf.shared.tState.value.dispose();
  if (Array.isArray(nf.clearingsGroup.children)) {
    for (const ch of [...nf.clearingsGroup.children]) { ch.geometry?.dispose?.(); ch.material?.dispose?.(); }
  }
  nf.group.clear();
}
