// @ts-check

import { GROUND_Y, UNIT } from './network-forest-camera-pure.js';
import {
  activeThreads, archPoints, bezierCurve, dosageGoal, dosageRaw, dosageStep, HUMAN_POINT, legPoints, liveLink, MINUTE_MS,
  piecesOf, talkingAt, WEB_SEGMENTS,
} from './network-forest-messages-pure.js';

const BIRTH_RISE = 40, DYN_CAP = 1200, GLOW_CAP = 600;
const HUM = [HUMAN_POINT.x, HUMAN_POINT.y, HUMAN_POINT.z];

const NEARBY = `float young=1.0-smoothstep(0.45,0.80,age), i0=floor(iM.w/10000.0), len=iM.w-i0*10000.0, tt=(i0+position.x)/7.0, off=min(tt,1.0-tt)*len, mid=smoothstep(60.0,240.0,off), seen=mix(mix(1.5,0.20,mid),mix(1.0,0.34,mid),young); thin=uNear*(1.0-smoothstep(1500.0,3000.0,uDist))*(1.0-lit)*(iM.w>0.0?1.0:0.0);`;

/** @type {Record<string, string>} */
const KIND_CODE = {
  birth: 'if(age<0.0) al=0.0; al*=mix(1.0,0.42,smoothstep(0.0,6.0,age))*mix(1.0,0.14,uFocus); if(age>=0.0) al=mix(al,0.95,lit);',
  trace: 'if(age<0.0) al=0.0; else al=mix(al*mix(mix(mix(0.32,0.52,uDose),mix(0.16,0.30,uDose),smoothstep(2200.0,6000.0,uDist)),1.0,1.0-smoothstep(0.45,0.80,age))*mix(1.0,k>4.0?0.22:0.0,uFocus),max(al,0.8),lit);',
  plan: 'if(uAt<iM.z||uAt>=iM.x) al=0.0; else al=mix(al*mix(mix(0.50,0.26,smoothstep(3500.0,6000.0,uDist)),1.0,1.0-smoothstep(120.0,330.0,uAt-iM.w))*mix(1.0,0.10,uFocus),1.0,lit);',
  plain: 'al*=mix(1.0,0.3,uFocus);',
};

const GOLD_DECLARED = /uniform\s+float\s+[^;]*\buGold\b/;
const MAIN = /void\s+main\s*\(\s*\)\s*\{/;
const NORMAL_BLENDING = 1;
const INK = `const vec3 PAPER=vec3(0.969,0.973,0.980); vec3 ink(vec3 c){ float v=max(max(c.r,max(c.g,c.b)),0.0001); vec3 n=c/v; vec3 d=pow(n,vec3(1.7)); float l=dot(d,vec3(0.3,0.59,0.11)); return d*min(1.0,0.36/l); }`;

/**
 * @param {any} material
 * @param {boolean} additive
 * @param {number} glowOrder
 * @returns {void} the light theme: an ink laid on the paper instead of a light added to the ground
 */
export function toLight(material, additive, glowOrder) {
  const source = material.fragmentShader;
  if (!material.uniforms.uGold) material.uniforms.uGold = { value: 0 };
  const body = source.replace(MAIN, `${INK} void dark(){`);
  const gold = 'vec3 o=uGold>0.5?vec3(0.71,0.47,0.0):ink(c);';
  material.fragmentShader = (GOLD_DECLARED.test(source) ? '' : 'uniform float uGold; ') + body + (additive
    ? ` void main(){ dark(); vec3 c=gl_FragColor.rgb; float v=clamp(max(c.r,max(c.g,c.b)),0.0,1.0); ${gold} gl_FragColor=vec4(o,clamp(gl_FragColor.a*v*${glowOrder === 9 ? '(uGold>0.5?1.0:0.35)' : '1.25'},0.0,1.0)); }`
    : ` void main(){ dark(); vec3 c=gl_FragColor.rgb; float v=clamp(max(c.r,max(c.g,c.b)),0.0,1.0); ${gold} gl_FragColor=vec4(mix(PAPER,o,pow(v,0.75)),gl_FragColor.a); }`);
  material.blending = NORMAL_BLENDING;
  material.needsUpdate = true;
}

/**
 * @param {any} THREE
 * @param {Record<string, any>} uniforms
 * @param {string} kind
 * @param {boolean} over
 * @param {boolean} rise the geometry is relative to the instant, lifted by it
 * @param {boolean} gold
 * @param {boolean} light
 * @returns {any} the material of a line of one kind
 */
function lineMaterial(THREE, uniforms, kind, over, rise, gold, light) {
  const trace = kind === 'trace';
  let vertex = `attribute vec4 iA,iB,iC,iM; attribute vec3 iP,iQ; uniform vec2 uRes; uniform float uFocus,uMax,uAt,uFresh,uDist,uNear,uDose; varying vec4 vC; varying float vS,vH,vY;
  void main(){ float age=(uAt-iM.z)/330.0, lit=iM.y*uFocus, k=iM.x, al=iC.a; ${KIND_CODE[kind]} ${over ? 'al*=0.38*step(0.5,iM.y)*uFocus;' : ''}
    vec4 a=viewMatrix*vec4(iA.xyz,1.0), b=viewMatrix*vec4(iB.xyz,1.0); float n=-9.0, thin=0.0; ${trace ? NEARBY : ''} if(al<0.02||(a.z>n&&b.z>n)){ gl_Position=vec4(2,2,2,1); return; } if(a.z>n) a=mix(b,a,(b.z-n)/(b.z-a.z)); else if(b.z>n) b=mix(a,b,(a.z-n)/(a.z-b.z));
    vec4 ca=projectionMatrix*a, cb=projectionMatrix*b; vec2 h=uRes*0.5, sa=ca.xy/ca.w*h, sb=cb.xy/cb.w*h; vec2 d=sb-sa; float l=length(d); d=l>1e-4?d/l:vec2(1,0);
    bool f=position.x<0.5; vec4 c=f?ca:cb; float z=f?-a.z:-b.z, w=iA.w*(1.0+0.6*lit), px=clamp(w*projectionMatrix[1][1]*uRes.y*0.5/z, k>0.5&&k<1.5?1.7:1.0, uMax*(1.0+1.2*lit)*(k<0.5?0.9:1.0));
    ${trace ? 'px=mix(px,min(px,mix(1.15,2.2,young)),thin); al*=mix(1.0,seen*mix(0.35,1.0,smoothstep(0.25,0.7,z/uDist)),thin);' : ''} ${kind === 'birth' ? 'px=mix(px,min(px,1.6),uNear*(1.0-smoothstep(1500.0,3000.0,uDist))*(1.0-lit));' : ''} vH=px*0.5; float ext=vH*2.0+1.0;
    vec2 nr=vec2(-d.y,d.x), o=nr*position.y*ext; vec3 fr3=f?iP:iQ, me=f?iA.xyz:iB.xyz; if(distance(fr3,me)>0.01){ vec4 v=viewMatrix*vec4(fr3,1.0); if(v.z<n){ vec4 cf=projectionMatrix*v; vec2 sf=cf.xy/cf.w*h, e=f?sa-sf:sf-sb; float el=length(e); if(el>1e-3){ e/=el; vec2 mn=nr+vec2(-e.y,e.x); float ml=length(mn); if(ml>0.5){ mn/=ml; o=mn*position.y*ext/max(0.5,dot(mn,nr)); } } } }
    c.xy+=o/h*c.w; gl_Position=c; vS=position.y*ext; vY=f?iA.y:iB.y; vC=vec4(iC.rgb,al*mix(1.0,0.45,smoothstep(1.0,1.75,z/uDist))); }`;
  if (rise) vertex = vertex.replace(/iA\.xyz/g, '(iA.xyz+vec3(0.0,uAt,0.0))').replace(/iB\.xyz/g, '(iB.xyz+vec3(0.0,uAt,0.0))').replace('f?iP:iQ', '(f?iP:iQ)+vec3(0.0,uAt,0.0)');
  const fragment = `uniform float uAt,uGold; varying vec4 vC; varying float vS,vH,vY; void main(){ float d=abs(vS), core=1.0-smoothstep(vH-0.6,vH+0.6,d), halo=pow(max(0.0,1.0-d/(vH*2.0+1.0)),2.0)*0.22, a=max(core,halo)*vC.a; ${kind === 'birth' || trace ? 'if(vY>uAt) discard;' : ''} if(a<0.004) discard; gl_FragColor=vec4(vC.rgb,a); }`;
  const material = new THREE.ShaderMaterial({ uniforms: { ...uniforms, uGold: { value: gold ? 1 : 0 } }, vertexShader: vertex, fragmentShader: fragment,
    transparent: true, depthWrite: false, depthTest: !over, side: THREE.DoubleSide, blending: trace ? THREE.AdditiveBlending : THREE.NormalBlending });
  if (light) toLight(material, trace, 0);
  return material;
}

/**
 * @param {any} THREE
 * @param {Record<string, any>} uniforms
 * @param {boolean} present
 * @param {boolean} light
 * @returns {any} the material of a node: at rest, or the sign of a discussion that speaks at the instant
 */
function dotMaterial(THREE, uniforms, present, light) {
  const body = present
    ? 'float hot=step(0.0,iA.w), r=clamp(abs(iA.w)*px,mix(2.0,5.0,hot),mix(6.5,9.5,hot)); vA=mix(0.62,1.0,max(hot,1.0-smoothstep(3500.0,6000.0,uDist)))*mix(mix(1.0,0.16,uFocus),1.0,iL*uFocus);'
    : 'float young=1.0-smoothstep(0.45,0.80,age), r=clamp(5.0*px,1.3,3.6)*mix(1.0,1.4,uDose)*(1.0+0.35*young+0.5*lit); vA=(age<0.0||iA.y>uAt)?0.0:mix(mix(mix(0.50,0.85,uDose)*mix(1.0,0.5,smoothstep(2200.0,6000.0,uDist)),0.95,young)*mix(1.0,0.0,uFocus),1.0,lit); vA*=mix(1.0,0.45,smoothstep(1.0,1.75,-v.z/uDist));';
  const colour = present
    ? 'vec3 c=mix(vec3(0.86,1.0,0.95),vec3(0.02,0.10,0.09),smoothstep(0.62-w,0.62+w,d)); c=mix(c,vec3(0.56,0.90,0.80),smoothstep(0.80-w,0.80+w,d));'
    : 'vec3 c=vec3(0.74,0.97,0.92);';
  const material = new THREE.ShaderMaterial({ uniforms, transparent: true, depthWrite: false,
    vertexShader: `attribute vec4 iA; attribute float iL; uniform vec2 uRes; uniform float uAt,uFocus,uDist,uDose; varying vec2 vP; varying float vA;
  void main(){ vP=position.xy; float age=(uAt-iA.w)/330.0; vec4 v=viewMatrix*vec4(iA.xyz,1.0); float px=projectionMatrix[1][1]*uRes.y*0.5/-v.z, lit=iL*uFocus;
  ${body}
  vec4 c=projectionMatrix*v; c.xy+=position.xy*(r+1.5)/(uRes*0.5)*c.w; c.z-=0.0004*c.w; if(vA<0.02||v.z>-9.0) c=vec4(2,2,2,1); gl_Position=c; vP*=(r+1.5)/r; }`,
    fragmentShader: `varying vec2 vP; varying float vA; void main(){ float d=length(vP), w=fwidth(d); if(d>1.0+w) discard; ${colour} gl_FragColor=vec4(c,vA*(1.0-smoothstep(1.0-w,1.0+w,d))); }` });
  if (light) toLight(material, false, 0);
  return material;
}

/**
 * @param {any} THREE
 * @param {Record<string, any>} uniforms
 * @param {boolean} light
 * @param {boolean} gold the light of the human
 * @returns {any} the light of a discussion and of the human, added to the ground
 */
function glowMaterial(THREE, uniforms, light, gold) {
  const material = new THREE.ShaderMaterial({ uniforms: { ...uniforms, uGold: { value: gold ? 1 : 0 } }, transparent: true, depthWrite: false, blending: THREE.AdditiveBlending,
    vertexShader: 'attribute vec4 iA,iC; varying vec2 vP; varying vec4 vC; void main(){ vP=position.xy; vC=iC; vec4 p=viewMatrix*vec4(iA.xyz,1.0); p.xy+=position.xy*iA.w; p.z+=iA.w*0.5; gl_Position=projectionMatrix*p; }',
    fragmentShader: 'uniform float uGold; varying vec2 vP; varying vec4 vC; void main(){ float d=dot(vP,vP); if(d>1.0) discard; float k=1.0-sqrt(d); gl_FragColor=vec4(vC.rgb,vC.a*k*k); }' });
  if (light) toLight(material, true, 9);
  return material;
}

/**
 * @param {number[][]} points
 * @param {Record<string, any>} extra
 * @returns {any[]} the pieces of a line, with what they carry
 */
function segments(points, extra) {
  return piecesOf(points).map((p, i) => ({ ...p, ...extra, far: extra.far ?? i }));
}

/**
 * @param {any} THREE
 * @param {any[]} lines
 * @param {number | null} capacity
 * @returns {any} the instanced quads of the lines, filled from their pieces
 */
function lineGeometry(THREE, lines, capacity) {
  const n = capacity ?? Math.max(1, lines.length);
  const dynamic = capacity !== null;
  const g = new THREE.InstancedBufferGeometry();
  g.setAttribute('position', new THREE.Float32BufferAttribute([0, -1, 0, 1, -1, 0, 1, 1, 0, 0, 1, 0], 3));
  g.setIndex([0, 1, 2, 0, 2, 3]);
  const sizes = { iA: 4, iB: 4, iP: 3, iQ: 3, iC: 4, iM: 4 };
  /** @type {Record<string, Float32Array>} */
  const arrays = {};
  for (const key of Object.keys(sizes)) {
    arrays[key] = new Float32Array(n * sizes[/** @type {'iA'} */ (key)]);
    const attribute = new THREE.InstancedBufferAttribute(arrays[key], sizes[/** @type {'iA'} */ (key)]);
    if (dynamic) attribute.setUsage(THREE.DynamicDrawUsage);
    g.setAttribute(key, attribute);
  }
  g.userData.arrays = arrays;
  fillLines(g, lines);
  return g;
}

/**
 * @param {any} g
 * @param {any[]} lines
 */
export function fillLines(g, lines) {
  const count = Math.min(lines.length, g.userData.arrays.iA.length / 4);
  const { iA: a, iB: b, iP: p, iQ: q, iC: c, iM: m } = g.userData.arrays;
  for (let i = 0; i < count; i++) {
    const s = lines[i], j = i * 4;
    a.set(s.a, j); a[j + 3] = s.w;
    b.set(s.b, j); b[j + 3] = s.w;
    p.set(s.p || s.a, i * 3);
    q.set(s.q || s.b, i * 3);
    c.set(s.c, j); c[j + 3] = s.o;
    m[j] = s.kind; m[j + 1] = s.lit || 0; m[j + 2] = s.t; m[j + 3] = s.far || 0;
  }
  for (const key of Object.keys(g.userData.arrays)) {
    const attribute = g.getAttribute(key);
    if (attribute) attribute.needsUpdate = true;
  }
  g.instanceCount = count;
}

/**
 * @param {any} THREE
 * @param {number} capacity
 * @returns {any} the instanced quads of the nodes, one per discussion's node at a time
 */
function quadGeometry(THREE, capacity) {
  const g = new THREE.InstancedBufferGeometry();
  g.setAttribute('position', new THREE.Float32BufferAttribute([-1, -1, 0, 1, -1, 0, 1, 1, 0, -1, 1, 0], 3));
  g.setIndex([0, 1, 2, 0, 2, 3]);
  const a = new THREE.InstancedBufferAttribute(new Float32Array(capacity * 4), 4);
  const l = new THREE.InstancedBufferAttribute(new Float32Array(capacity), 1);
  a.setUsage(THREE.DynamicDrawUsage);
  l.setUsage(THREE.DynamicDrawUsage);
  g.setAttribute('iA', a);
  g.setAttribute('iL', l);
  g.instanceCount = 0;
  return g;
}

/**
 * @param {any} THREE
 * @param {number} capacity
 * @returns {any} the instanced quads of the lights: a position, a size, a colour and an alpha each
 */
function glowGeometry(THREE, capacity) {
  const g = new THREE.InstancedBufferGeometry();
  g.setAttribute('position', new THREE.Float32BufferAttribute([-1, -1, 0, 1, -1, 0, 1, 1, 0, -1, 1, 0], 3));
  g.setIndex([0, 1, 2, 0, 2, 3]);
  const a = new THREE.InstancedBufferAttribute(new Float32Array(capacity * 4), 4);
  const c = new THREE.InstancedBufferAttribute(new Float32Array(capacity * 4), 4);
  a.setUsage(THREE.DynamicDrawUsage);
  c.setUsage(THREE.DynamicDrawUsage);
  g.setAttribute('iA', a);
  g.setAttribute('iC', c);
  g.instanceCount = 0;
  return g;
}

/**
 * @param {any} THREE
 * @param {boolean} light
 * @param {{ wax: number[], gold: number[], mint: number[] }} palette the colours of the scene, read from its tokens
 * @returns {any} the messages of the forest: their lines, nodes, arches and lights, drawn in one group
 */
export function makeMessages(THREE, light, palette) {
  const uniforms = { uAt: { value: 0 }, uFocus: { value: 0 }, uRes: { value: new THREE.Vector2() }, uDist: { value: 5700 },
    uFresh: { value: 1 }, uMax: { value: 3 }, uNear: { value: 1 }, uDose: { value: 0 } };
  const mat = {
    birth: lineMaterial(THREE, uniforms, 'birth', false, false, false, light),
    birthOver: lineMaterial(THREE, uniforms, 'birth', true, false, false, light),
    trace: lineMaterial(THREE, uniforms, 'trace', false, false, false, light),
    goldTrace: lineMaterial(THREE, uniforms, 'trace', false, false, true, light),
    plan: lineMaterial(THREE, uniforms, 'plan', false, true, false, light),
    ring: lineMaterial(THREE, uniforms, 'plain', false, true, false, light),
    goldPlain: lineMaterial(THREE, uniforms, 'plain', false, false, true, light),
    node: dotMaterial(THREE, uniforms, false, light),
    present: dotMaterial(THREE, uniforms, true, light),
    glow: glowMaterial(THREE, uniforms, light, false),
    goldGlow: glowMaterial(THREE, uniforms, light, true),
  };
  const group = new THREE.Group();
  const part = (/** @type {any} */ geometry, /** @type {any} */ material, /** @type {number} */ order) => {
    const mesh = new THREE.Mesh(geometry, material);
    mesh.frustumCulled = false;
    mesh.renderOrder = order;
    group.add(mesh);
    return mesh;
  };
  const empty = lineGeometry(THREE, [], null);
  const parts = {
    births: part(empty, mat.birth, 5),
    birthOver: part(empty, mat.birthOver, 7),
    legs: part(empty, mat.trace, 6),
    gold: part(empty, mat.goldTrace, 6.2),
    webs: part(empty, mat.plan, 6.4),
    rings: part(empty, mat.ring, 3),
    dyn: part(lineGeometry(THREE, [], DYN_CAP), mat.goldPlain, 3),
    nodes: part(quadGeometry(THREE, 1), mat.node, 6.6),
    present: part(quadGeometry(THREE, 1), mat.present, 9.4),
    glows: part(glowGeometry(THREE, GLOW_CAP), mat.glow, 9),
    workGlows: part(glowGeometry(THREE, GLOW_CAP), mat.glow, 9),
    goldGlows: part(glowGeometry(THREE, 4), mat.goldGlow, 9),
  };
  parts.birthOver.visible = false;
  return { THREE, group, uniforms, light, mat, parts, palette, dose: null, goal: null, humans: [], threads: [], curves: [], ringIsland: [],
    islandRepos: [] };
}

/**
 * @param {any} m
 * @param {string} key
 * @param {any} geometry
 */
function swapGeometry(m, key, geometry) {
  const mesh = m.parts[key];
  if (mesh.geometry) mesh.geometry.dispose();
  mesh.geometry = geometry;
}

/**
 * @param {any} m the messages of the view
 * @param {{ nowMs: number, placeOf: (root: string) => { x: number, z: number } | undefined,
 *   rgbOf: (root: string) => [number, number, number] | null, threads: any[], births: any[], humans: any[],
 *   islands: { repo: string, x: number, z: number, R: number, rgb: [number, number, number] }[] }} model
 */
export function setMessages(m, model) {
  const { THREE } = m;
  const Y = (/** @type {number} */ ms) => ((ms - model.nowMs) / MINUTE_MS) * UNIT + GROUND_Y;
  /** @type {any[]} */
  const births = [];
  /** @type {any[]} */
  const legs = [];
  /** @type {any[]} */
  const gold = [];
  /** @type {any[]} */
  const webs = [];
  /** @type {any[]} */
  const rings = [];
  /** @type {number[]} */
  const nodes = [];
  for (const b of model.births) {
    const from = model.placeOf(b.launcher), to = model.placeOf(b.child), rgb = model.rgbOf(b.child);
    if (!from || !to || !rgb) continue;
    const y0 = Y(b.startMs), y1 = y0 + BIRTH_RISE;
    const A = [from.x, y0, from.z], B = [to.x, y1, to.z];
    const q = (/** @type {number} */ k, /** @type {number} */ f) => [A[0] + (B[0] - A[0]) * k, y0 + (y1 - y0) * f, A[2] + (B[2] - A[2]) * k];
    births.push(...segments(bezierCurve(A, q(0.45, 0.33), q(0.98, 0.55), B, 12), { c: rgb, o: 0.2, w: 4, kind: 0, t: y0, root: b.child, launcher: b.launcher }));
  }
  for (const t of model.threads) {
    for (const c of t.curves) {
      if (!c.node) continue;
      const y = Y(c.atMs), q = [c.node.x, y, c.node.z];
      for (const root of c.people) {
        const s = model.placeOf(root);
        if (!s) continue;
        const me = root === c.author;
        legs.push(...farSegments(legPoints(s, y, q), { c: m.palette.wax, w: me ? 4.4 : 2.9, kind: 3, t: y, o: me ? 0.78 : 0.42, thread: t.thread, root },
          Math.hypot(s.x - q[0], s.z - q[2])));
      }
    }
    for (const w of t.webs) {
      const y0 = Y(w.y0Ms), y1 = Y(w.y1Ms), far = Y(w.talkedMs);
      for (const root of w.people) {
        const s = model.placeOf(root);
        if (s) webs.push(...segments(archPoints(s, w.node, w.h), { c: m.palette.mint, o: 0.8, w: 3.4, kind: y1, t: y0, far, thread: t.thread, root }));
      }
    }
  }
  for (const h of model.humans) {
    const y = Y(h.atMs), q = [h.node.x, y, h.node.z], a = [HUM[0], y, HUM[2]];
    const at = (/** @type {number} */ k) => [a[0] + (q[0] - a[0]) * k, y, a[2] + (q[2] - a[2]) * k];
    gold.push(...farSegments(bezierCurve(a, at(0.33), at(0.67), q, WEB_SEGMENTS), { c: m.palette.gold, w: 4.4, kind: 5, t: y, o: 0.78, root: h.root },
      Math.hypot(q[0] - a[0], q[2] - a[2])));
    gold.push(...farSegments(legPoints(h.place, y, q), { c: m.palette.gold, w: 4.4, kind: 5, t: y, o: 0.78, root: h.root },
      Math.hypot(h.place.x - q[0], h.place.z - q[2])));
  }
  if (model.humans.length > 0) {
    for (let y = Y(model.nowMs - 1200 * MINUTE_MS); y < GROUND_Y; y += 60) {
      gold.push({ a: [HUM[0], y, HUM[2]], b: [HUM[0], y + 60, HUM[2]], c: m.palette.gold, w: 6, kind: 5, t: y, o: 0.5 });
    }
  }
  model.islands.forEach((isl, idx) => {
    const r = isl.R + 46, ring = [];
    for (let j = 0; j <= 64; j++) {
      const a = j / 64 * 2 * Math.PI;
      ring.push([isl.x + Math.cos(a) * r, 0, isl.z + Math.sin(a) * r]);
    }
    for (const s of segments(ring, { c: isl.rgb, o: 0.3, w: 4, kind: 2, t: 0 })) rings.push({ ...s, isl: idx });
  });
  for (const t of model.threads) {
    for (const c of t.curves) if (c.node) nodes.push(c.node.x, Y(c.atMs), c.node.z, Y(c.atMs));
  }
  m.lines = { births, legs, gold, webs };
  m.nodeThreads = model.threads.flatMap((/** @type {any} */ t) => t.curves.filter((/** @type {any} */ c) => c.node).map(() => t.thread));
  m.ringIsland = rings.map((r) => r.isl);
  m.humans = model.humans;
  m.threads = model.threads;
  m.curves = model.threads.flatMap((/** @type {any} */ t) => t.curves);
  m.islandRepos = model.islands.map((/** @type {any} */ i) => i.repo);
  m.islands = model.islands;
  swapGeometry(m, 'births', lineGeometry(THREE, births, null));
  m.parts.birthOver.geometry = m.parts.births.geometry;
  swapGeometry(m, 'legs', lineGeometry(THREE, legs, null));
  swapGeometry(m, 'gold', lineGeometry(THREE, gold, null));
  swapGeometry(m, 'webs', lineGeometry(THREE, webs, null));
  swapGeometry(m, 'rings', lineGeometry(THREE, rings, null));
  swapGeometry(m, 'nodes', nodeGeometry(THREE, nodes));
  swapGeometry(m, 'present', quadGeometry(THREE, Math.max(1, model.threads.length)));
  m.presentThreads = [];
  applyChoice(m);
}

/**
 * @param {any} m
 * @param {{ thread: number | null, root: string | null }} choice the discussion or the session chosen
 */
export function setChoice(m, choice) {
  m.choice = choice;
  applyChoice(m);
}

/**
 * @param {any} m
 * @param {number} thread
 * @returns {number} 1 when the discussion is the one chosen, else 0
 */
function litOf(m, thread) {
  return m.choice && m.choice.thread !== null && thread === m.choice.thread ? 1 : 0;
}

/**
 * @param {any} m
 */
function applyChoice(m) {
  const c = m.choice || { thread: null, root: null };
  const lit = (/** @type {any} */ s) => (c.thread !== null && s.thread === c.thread) || (c.root !== null && (s.root === c.root || s.launcher === c.root)) ? 1 : 0;
  for (const key of ['births', 'legs', 'gold', 'webs']) {
    const g = m.parts[key].geometry;
    const arr = g.userData.arrays.iM;
    m.lines[key].forEach((/** @type {any} */ s, /** @type {number} */ i) => { arr[i * 4 + 1] = lit(s); });
    g.getAttribute('iM').needsUpdate = true;
  }
  const nodes = m.parts.nodes.geometry.getAttribute('iL');
  m.nodeThreads.forEach((/** @type {number} */ t, /** @type {number} */ i) => { nodes.array[i] = litOf(m, t); });
  nodes.needsUpdate = true;
}

/**
 * @param {any} THREE
 * @param {number[]} values four numbers per node: its place, then its height twice
 * @returns {any} the nodes of the discussions, at rest in their place
 */
function nodeGeometry(THREE, values) {
  const g = quadGeometry(THREE, Math.max(1, values.length / 4));
  g.getAttribute('iA').array.set(values);
  g.getAttribute('iA').needsUpdate = true;
  g.instanceCount = values.length / 4;
  return g;
}

/**
 * @param {number[][]} points
 * @param {Record<string, any>} extra
 * @param {number} dist the distance the line runs over, the far pieces are the ones beyond it
 * @returns {any[]} the pieces of a line, each one far from the other by its place along it
 */
function farSegments(points, extra, dist) {
  return segments(points, extra).map((s, i) => ({ ...s, far: i * 10000 + Math.min(9999, dist) }));
}

/**
 * @param {any} m
 * @param {{ atMs: number, at: number, dist: number, width: number, height: number, focus: number, dt: number, reduced: boolean,
 *   works: Map<string, number>, linked: Set<number> }} f the instant looked at, in minutes and in the scene's height, the view, and the discussions linked to the choice
 */
export function frameMessages(m, f) {
  const u = m.uniforms;
  u.uAt.value = f.at;
  u.uFocus.value = f.focus;
  u.uRes.value.set(f.width, f.height);
  u.uDist.value = f.dist;
  u.uMax.value = 2.4 + 1.8 * smooth((4500 - f.dist) / 3000);
  u.uFresh.value = 0.40 + 0.5 * smooth((2900 - f.dist) / 1500);
  const goal = dosageGoal(m.goal, dosageRaw(activeThreads(m.curves, f.atMs)));
  m.goal = goal;
  m.dose = m.dose === null || f.reduced ? goal : dosageStep(m.dose, goal, f.dt);
  u.uDose.value = m.dose;
  m.parts.birthOver.visible = f.focus > 0;
  frameRings(m, f.works);
  frameNow(m, f);
}

/**
 * @param {number} x
 * @returns {number} the smooth step of x between 0 and 1
 */
function smooth(x) {
  const c = Math.min(1, Math.max(0, x));
  return c * c * (3 - 2 * c);
}

/**
 * @param {any} m
 * @param {Map<string, number>} works the sessions at work in each project
 */
function frameRings(m, works) {
  const attribute = m.parts.rings.geometry.getAttribute('iC');
  const alpha = m.islandRepos.map((/** @type {string} */ repo) => 0.8 + 0.2 * Math.min(1, (works.get(repo) || 0) / 4));
  for (let i = 0; i < m.ringIsland.length; i++) attribute.array[i * 4 + 3] = alpha[m.ringIsland[i]];
  attribute.needsUpdate = true;
}

/**
 * @param {any} m
 * @param {{ atMs: number, at: number, focus: number, linked: Set<number> }} f
 */
function frameNow(m, f) {
  const present = [], glows = [];
  m.presentThreads = [];
  for (const t of m.threads) {
    const web = t.webs.find((/** @type {any} */ w) => f.atMs >= w.y0Ms && f.atMs < w.y1Ms);
    if (!web) continue;
    const top = f.at + web.h;
    m.presentThreads.push(t.thread);
    const talking = talkingAt(web.talkedMs, f.atMs);
    present.push(web.node.x, top, web.node.z, (talking ? 1 : -1) * (7 + 1.4 * Math.min(6, web.people.length)));
    if (talking) glows.push(web.node.x, top, web.node.z, 34, ...m.palette.mint, 0.6 * (f.linked?.has(t.thread) || !f.focus ? 1 : 1 - 0.92 * f.focus));
  }
  fillQuads(m.parts.present, present, 4);
  const presentLit = m.parts.present.geometry.getAttribute('iL');
  m.presentThreads.forEach((/** @type {number} */ t, /** @type {number} */ i) => { presentLit.array[i] = litOf(m, t); });
  presentLit.needsUpdate = true;
  fillQuads(m.parts.glows, glows, 8);
  const hy = f.at + HUM[1], goldGlows = [], dyn = [], seen = new Set();
  for (const h of m.humans) {
    if (!liveLink(h.atMs, f.atMs) || seen.has(h.root)) continue;
    seen.add(h.root);
    const s = h.place;
    dyn.push(...segments(bezierCurve([HUM[0], hy, HUM[2]], [s.x / 2, hy + 30, (HUM[2] + s.z) / 2], [s.x, f.at + 260, s.z], [s.x, f.at + 6, s.z], 18),
      { c: m.palette.gold, o: 0.75, w: 5, kind: 2, t: 0 }));
  }
  const outerSize = m.light ? 115 : 210, outerAlpha = m.light ? 0.18 : 0.9, innerAlpha = m.light ? 0.65 : 1;
  if (dyn.length > 0) goldGlows.push(
    HUM[0], hy, HUM[2], outerSize, ...m.palette.gold, outerAlpha * (1 - 0.8 * f.focus),
    HUM[0], hy, HUM[2], 60, 1, 0.93, 0.7, innerAlpha * (1 - 0.8 * f.focus),
  );
  fillQuads(m.parts.goldGlows, goldGlows, 8);
  fillLines(m.parts.dyn.geometry, dyn);
}

/**
 * @param {any} mesh
 * @param {number[]} values four numbers a node (its place and its time), or eight a light (also its colour and alpha)
 * @param {number} stride
 */
function fillQuads(mesh, values, stride) {
  const g = mesh.geometry;
  const a = g.getAttribute('iA').array;
  const c = g.getAttribute('iC')?.array;
  const count = Math.min(values.length / stride, a.length / 4);
  for (let i = 0; i < count; i++) {
    a.set(values.slice(i * stride, i * stride + 4), i * 4);
    if (stride === 8 && c) c.set(values.slice(i * 8 + 4, i * 8 + 8), i * 4);
  }
  g.instanceCount = count;
  g.getAttribute('iA').needsUpdate = true;
  if (c) g.getAttribute('iC').needsUpdate = true;
}

/**
 * @param {any} m
 * @param {number[]} halos eight values per halo: its place and size, then its colour and alpha
 */
export function setHalos(m, halos) {
  fillQuads(m.parts.workGlows, halos, 8);
}

/**
 * @param {any} m
 */
export function disposeMessages(m) {
  for (const key of Object.keys(m.parts)) {
    if (key === 'birthOver') continue;
    m.parts[key].geometry.dispose();
  }
  for (const key of Object.keys(m.mat)) m.mat[key].dispose();
  m.group.clear();
}
