/*
 * Odea v2 — the user's interface, network-city-towers.js:
 * the towers of the city, all in one draw per kind: six-sided, full and lit from the foot to
 * the top at work, floor over floor with a light that climbs them, an outline at rest; and the
 * light they throw on the ground.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { CITY_FLOOR, CITY_PAUSE } from './network-city-rise-pure.js';
import { graph } from './network-graph.js';
import { paletteScene } from './network-palette.js';

const SIDES = 6;

/**
 * The color of what stands on a project: that of the project, brighter at work, dulled at rest.
 *
 * @param {any} V @param {string} repo @param {boolean} working
 */
export function groundTint(V, repo, working) {
  const g = /** @type {any} */ (graph), P = paletteScene();
  const color = new V.THREE.Color((g.repoTints && g.repoTints.get(repo)) || P.gris);
  // on a light ground a lighter color would fade into it
  if (working) return P.clair ? color : color.lerp(new V.THREE.Color('#ffffff'), 0.25);
  return color.lerp(new V.THREE.Color(P.gris), 0.25);
}

/** A six-sided tower of radius 1 and height 1, with its cap. */
function towerShape(/** @type {any} */ T) {
  /** @type {number[]} */ const position = [], uv = [], normal = [], cap = [], index = [];
  const corner = (/** @type {number} */ k) => { const a = k / SIDES * Math.PI * 2 + Math.PI / 6; return [Math.cos(a), Math.sin(a)]; };
  for (let k = 0; k < SIDES; k++) {
    const [x0, z0] = corner(k), [x1, z1] = corner(k + 1), side = position.length / 3;
    position.push(x0, 0, z0, x1, 0, z1, x1, 1, z1, x0, 1, z0);
    uv.push(0, 0, 1, 0, 1, 1, 0, 1);
    const nx = (x0 + x1) / 2, nz = (z0 + z1) / 2, long = Math.hypot(nx, nz);
    for (let i = 0; i < 4; i++) { normal.push(nx / long, 0, nz / long); cap.push(0); }
    index.push(side, side + 2, side + 1, side, side + 3, side + 2);
    const top = position.length / 3;
    position.push(0, 1, 0, x0, 1, z0, x1, 1, z1);
    uv.push(0.5, 1, 0.5, 0, 0.5, 0);
    for (let i = 0; i < 3; i++) { normal.push(0, 1, 0); cap.push(1); }
    index.push(top, top + 2, top + 1);
  }
  const g = new T.InstancedBufferGeometry();
  g.setAttribute('position', new T.Float32BufferAttribute(position, 3));
  g.setAttribute('uv', new T.Float32BufferAttribute(uv, 2));
  g.setAttribute('normal', new T.Float32BufferAttribute(normal, 3));
  g.setAttribute('cap', new T.Float32BufferAttribute(cap, 1));
  g.setIndex(index);
  return g;
}

/** One value per tower. */
const each = (/** @type {any} */ T, /** @type {any} */ g, /** @type {string} */ name, /** @type {number[]} */ values, /** @type {number} */ size) =>
  g.setAttribute(name, new T.InstancedBufferAttribute(new Float32Array(values), size));

/** An object the pointer goes through, always drawn. */
function still(/** @type {any} */ mesh) {
  mesh.frustumCulled = false;
  mesh.raycast = () => {};
  return mesh;
}

/**
 * @typedef {{x: number, z: number, r: number, h: number, color: {r: number, g: number, b: number},
 *   fill: number, edge: number, lift: number}} Tower `lift`: how white its top is
 */

/**
 * @param {any} T the 3D library @param {Tower[]} items @param {boolean} solid full towers hide what
 *   is behind them @param {boolean} light the theme @param {boolean} [floors] whether they show theirs
 */
export function towers(T, items, solid, light, floors = solid) {
  const g = towerShape(T);
  each(T, g, 'iPlace', items.flatMap((s) => [s.x, 0, s.z]), 3);
  each(T, g, 'iSize', items.flatMap((s) => [s.r, s.h]), 2);
  each(T, g, 'iColor', items.flatMap((s) => [s.color.r, s.color.g, s.color.b]), 3);
  each(T, g, 'iLook', items.flatMap((s) => [s.fill, s.edge, s.lift]), 3);
  // how far the light is in its climb; below zero when nothing moves
  each(T, g, 'iRun', items.map(() => -1), 1);
  g.instanceCount = items.length;
  const mesh = new T.Mesh(g, new T.ShaderMaterial({ transparent: !solid, depthWrite: solid, side: T.FrontSide,
    uniforms: { uLight: { value: light ? 1 : 0 }, uFloors: { value: floors ? 1 : 0 } },
    vertexShader: `attribute vec3 iPlace; attribute vec2 iSize; attribute vec3 iColor; attribute vec3 iLook; attribute float iRun, cap;
      varying vec2 vUv; varying vec3 vC, vM; varying float vCap, vShade, vTall, vRun;
      void main(){ vUv=uv; vC=iColor; vM=iLook; vCap=cap; vTall=iSize.y; vRun=iRun;
        vec3 p=vec3(position.x*iSize.x, position.y*iSize.y, position.z*iSize.x)+iPlace;
        vShade=cap>0.5 ? 1.0 : 0.60+0.40*max(0.0,dot(normal,normalize(vec3(-0.62,0.0,0.78))));
        gl_Position=projectionMatrix*viewMatrix*vec4(p,1.0); }`,
    fragmentShader: `uniform float uLight, uFloors; varying vec2 vUv; varying vec3 vC, vM;
      varying float vCap, vShade, vTall, vRun;
      float line(float d, float w){ return 1.0-smoothstep(w-0.6,w+0.6,d); }
      void main(){ vec2 f=max(fwidth(vUv),vec2(1e-5));
        float e=vCap>0.5 ? line(vUv.y/f.y,1.1) : max(line(min(vUv.x,1.0-vUv.x)/f.x,0.75),line(min(vUv.y,1.0-vUv.y)/f.y,1.1));
        float up=vCap>0.5?1.0:vUv.y;
        vec3 base=uLight>0.5 ? vC*(0.55+0.45*vShade)*(0.92+0.16*up) : vC*vShade*(0.62+0.38*up);
        vec3 lit=mix(base, vec3(1.0), uLight>0.5 ? 0.0 : vM.z*(0.04+0.34*up*up));
        vec3 edge=uLight>0.5 ? vC*0.55 : mix(vC,vec3(1.0),0.30);
        float a=max(vM.x, e*vM.y);
        if(a<0.01) discard;
        gl_FragColor=vec4(mix(lit, edge, e*vM.y*(vM.x>0.9?(uLight>0.5?0.75:0.45):1.0)),a);
        if(uFloors>0.5){
          float n=max(1.0,ceil(vTall/${CITY_FLOOR.toFixed(3)})), y=(vCap>0.5?vTall-0.01:vUv.y*vTall)/${CITY_FLOOR.toFixed(3)};
          float k=floor(y), joint=vCap>0.5?0.0:line(min(fract(y),1.0-fract(y))/max(fwidth(y),1e-5),0.9);
          // the light goes up floor by floor and leaves those below lit: the work piles up
          float level=vRun<-1.5 ? -9.0 : vRun<0.0 ? n-0.5 : vRun*(n+${CITY_PAUSE.toFixed(1)});
          float here=step(abs(k-floor(level)),0.5), done=step(k+0.5,floor(level));
          gl_FragColor.rgb*=vRun<0.0?1.0:1.0-0.30*(1.0-done)*(1.0-here);
          gl_FragColor.rgb=mix(gl_FragColor.rgb, vec3(1.0), here*(uLight>0.5?0.55:0.65));
          gl_FragColor.rgb*=1.0-0.45*joint;
        }
        #include <colorspace_fragment>
      }` }));
  mesh.renderOrder = solid ? 2 : 3;
  return still(mesh);
}

/**
 * Soft lights: lying on the ground (`flat`) or facing the camera.
 * @param {any} T @param {{x: number, y: number, z: number, size: number, flat: boolean,
 *   color: {r: number, g: number, b: number}, opacity: number}[]} items @param {boolean} add whether lights add up
 */
export function glows(T, items, add) {
  const g = new T.InstancedBufferGeometry();
  g.setAttribute('position', new T.Float32BufferAttribute([-1, -1, 0, 1, -1, 0, 1, 1, 0, -1, 1, 0], 3));
  g.setIndex([0, 1, 2, 0, 2, 3]);
  each(T, g, 'iPlace', items.flatMap((s) => [s.x, s.y, s.z, s.flat ? -s.size : s.size]), 4);
  each(T, g, 'iColor', items.flatMap((s) => [s.color.r, s.color.g, s.color.b, s.opacity]), 4);
  g.instanceCount = items.length;
  const mesh = new T.Mesh(g, new T.ShaderMaterial({ transparent: true, depthWrite: false, side: T.DoubleSide,
    blending: add ? T.AdditiveBlending : T.NormalBlending,
    vertexShader: `attribute vec4 iPlace, iColor; varying vec2 vP; varying vec4 vC;
      void main(){ vP=position.xy; vC=iColor; float s=abs(iPlace.w); vec4 p;
        if(iPlace.w<0.0) p=viewMatrix*vec4(iPlace.xyz+vec3(position.x*s,0.0,position.y*s),1.0);
        else { p=viewMatrix*vec4(iPlace.xyz,1.0); p.xy+=position.xy*s; }
        gl_Position=projectionMatrix*p; }`,
    fragmentShader: `varying vec2 vP; varying vec4 vC;
      void main(){ float d=length(vP); if(d>1.0) discard; gl_FragColor=vec4(vC.rgb,vC.a*pow(1.0-d,2.0));
        #include <colorspace_fragment>
      }` }));
  mesh.renderOrder = 1;
  return still(mesh);
}
