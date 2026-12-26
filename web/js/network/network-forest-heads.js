// @ts-check

import { icosaSign } from './network-icons.js';
import { toLight } from './network-forest-messages.js';

const SIZE = 64;
const HALF = SIZE / 2;
const SIGN_SCALE = 0.68;

/**
 * @param {string} tool
 * @returns {Uint8Array} the disc of a tool: red is the ring, green the sign, alpha the disc
 */
function discOf(tool) {
  const canvas = document.createElement('canvas');
  canvas.width = SIZE;
  canvas.height = SIZE;
  const g = /** @type {CanvasRenderingContext2D} */ (canvas.getContext('2d'));
  g.fillStyle = '#ffffff';
  g.save();
  g.translate(HALF, HALF);
  g.scale(SIGN_SCALE, SIGN_SCALE);
  g.translate(-HALF, -HALF);
  icosaSign(g, tool, HALF);
  g.restore();
  const mask = g.getImageData(0, 0, SIZE, SIZE).data;
  const out = new Uint8Array(SIZE * SIZE * 4);
  for (let y = 0; y < SIZE; y++) {
    for (let x = 0; x < SIZE; x++) {
      const dx = (x + 0.5) / HALF - 1, dy = (y + 0.5) / HALF - 1, d = Math.hypot(dx, dy);
      const i = (y * SIZE + x) * 4;
      out[i] = d > 0.72 && d < 0.91 ? 255 : 0;
      out[i + 1] = mask[((SIZE - 1 - y) * SIZE + x) * 4 + 3];
      out[i + 2] = 0;
      out[i + 3] = d < 0.91 ? 255 : 0;
    }
  }
  return out;
}

/**
 * @param {any} THREE
 * @param {boolean} light
 * @param {{ dark: number[] }} palette the colours of the scene, read from its tokens
 * @returns {any} the heads of the columns: one disc with the sign of the tool each, drawn over the scene
 */
export function makeHeads(THREE, light, palette) {
  return { THREE, light, group: new THREE.Group(), uniforms: { uRes: { value: new THREE.Vector2() }, uFocus: { value: 0 }, uFilter: { value: 0 }, uDark: { value: palette.dark } },
    textures: new Map(), byTool: new Map() };
}

/**
 * @param {any} h the heads of the view
 * @param {string} tool
 * @returns {any} the entry of a tool: its texture, its material and its instances, made once
 */
function entryOf(h, tool) {
  let e = h.byTool.get(tool);
  if (e) return e;
  const { THREE } = h;
  let texture = h.textures.get(tool);
  if (!texture) {
    texture = new THREE.DataTexture(discOf(tool), SIZE, SIZE, THREE.RGBAFormat);
    texture.minFilter = THREE.LinearFilter;
    texture.magFilter = THREE.LinearFilter;
    texture.needsUpdate = true;
    h.textures.set(tool, texture);
  }
  const material = new THREE.ShaderMaterial({ uniforms: { ...h.uniforms, tx: { value: texture } }, transparent: true, depthWrite: false,
    vertexShader: `attribute vec4 iA,iC; uniform vec2 uRes; varying vec2 vP; varying vec4 vC; varying float vW;
  void main(){ vP=position.xy; vC=iC; vW=step(0.0,iA.w); vec4 v=viewMatrix*vec4(iA.xyz,1.0); float px=projectionMatrix[1][1]*uRes.y*0.5/-v.z, r=clamp(abs(iA.w)*px, vW>0.5?9.0:5.0, vW>0.5?20.0:11.0);
  vec4 c=projectionMatrix*v; c.xy+=(position.xy*r+vec2(0.0,r*0.9))/(uRes*0.5)*c.w; c.z-=0.0006*c.w; if(v.z>-9.0) c=vec4(2,2,2,1); gl_Position=c; }`,
    fragmentShader: `uniform sampler2D tx; uniform float uFocus; uniform float uFilter; uniform vec3 uDark; varying vec2 vP; varying vec4 vC; varying float vW; void main(){ vec4 t=texture2D(tx,vP*0.5+0.5); if(t.a<0.05) discard; vec3 c=mix(uDark,mix(vC.rgb,vec3(1.0),0.12),t.r/max(t.a,0.01)); c=mix(c,vec3(1.0),t.g); float baseA=vW>0.5?0.96:(vC.a>0.5?0.85:0.32); gl_FragColor=vec4(c*(vW>0.5?1.0:0.72),t.a*baseA*mix(1.0,mix(0.14,1.0,vC.a),max(uFocus,uFilter))); }` });
  if (h.light) toLight(material, false, 9.5);
  const capacity = 16;
  const geometry = geometryOf(THREE, capacity);
  const mesh = new THREE.Mesh(geometry, material);
  mesh.frustumCulled = false;
  mesh.renderOrder = 9.5;
  h.group.add(mesh);
  e = { mesh, geometry, material, capacity };
  h.byTool.set(tool, e);
  return e;
}

/**
 * @param {any} THREE
 * @param {number} capacity the most heads one draw call carries
 * @returns {any} the quad of a head, instanced over the capacity: the draw call stops at its first count
 */
function geometryOf(THREE, capacity) {
  const geometry = new THREE.InstancedBufferGeometry();
  geometry.setAttribute('position', new THREE.Float32BufferAttribute([-1, -1, 0, 1, -1, 0, 1, 1, 0, -1, 1, 0], 3));
  geometry.setIndex([0, 1, 2, 0, 2, 3]);
  geometry.setAttribute('iA', new THREE.InstancedBufferAttribute(new Float32Array(capacity * 4), 4));
  geometry.setAttribute('iC', new THREE.InstancedBufferAttribute(new Float32Array(capacity * 4), 4));
  geometry.instanceCount = 0;
  return geometry;
}

/**
 * @param {any} h
 */
export function disposeHeads(h) {
  for (const e of h.byTool.values()) {
    e.geometry.dispose();
    e.material.dispose();
  }
  for (const t of h.textures.values()) t.dispose();
  h.group.clear();
}

/**
 * @param {any} h
 * @param {{ tool: string, x: number, y: number, z: number, work: boolean, rgb: [number, number, number], lit: number }[]} heads
 * @param {number} width
 * @param {number} height
 */
export function frameHeads(h, heads, width, height) {
  h.uniforms.uRes.value.set(width, height);
  /** @type {Map<string, any[]>} */
  const byTool = new Map();
  for (const head of heads) {
    const list = byTool.get(head.tool) || [];
    list.push(head);
    byTool.set(head.tool, list);
  }
  for (const e of h.byTool.values()) e.mesh.visible = false;
  for (const [tool, list] of byTool) {
    const e = entryOf(h, tool);
    if (list.length > e.capacity) {
      e.capacity = list.length * 2;
      e.geometry.dispose();
      e.geometry = geometryOf(h.THREE, e.capacity);
      e.mesh.geometry = e.geometry;
    }
    const a = e.geometry.getAttribute('iA').array, c = e.geometry.getAttribute('iC').array;
    list.forEach((head, i) => {
      a.set([head.x, head.y, head.z, head.work ? 32 : -18], i * 4);
      c.set([head.rgb[0], head.rgb[1], head.rgb[2], head.lit], i * 4);
    });
    e.geometry.getAttribute('iA').needsUpdate = true;
    e.geometry.getAttribute('iC').needsUpdate = true;
    e.geometry.instanceCount = list.length;
    e.mesh.visible = list.length > 0;
  }
}
