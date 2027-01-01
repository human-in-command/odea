import { BLOCK_HEIGHT } from './network-circuit-size-pure.ts';
import { levelSection } from './network-level-shape-pure.ts';
import { PLAIN_SKIN } from './network-palette-pure.ts';

export interface CircuitTower {
  x: number;
  z: number;
  r: number;
  h: number;
  level: string;
  color: { r: number; g: number; b: number };
  dimmed: boolean;
  glass: boolean;
  cumulative?: boolean;
  band: number;
  way: number;
  work?: boolean;
  bandAlpha?: number;
  white: number;
  flash: number;
}

interface TowerAttribute {
  array: Float32Array;
  needsUpdate: boolean;
  setUsage(u: unknown): void;
}
interface TowerGeometry {
  attributes: { iPlace: TowerAttribute; iRun: TowerAttribute; iState: TowerAttribute };
  setAttribute(name: string, attr: unknown): void;
  setIndex(index: number[]): void;
  instanceCount: number;
}
interface TowerMesh {
  geometry: TowerGeometry;
  frustumCulled: boolean;
  renderOrder: number;
  raycast: () => void;
}
interface TowerThree {
  InstancedBufferGeometry: new () => TowerGeometry;
  Float32BufferAttribute: new (arr: number[], size: number) => unknown;
  InstancedBufferAttribute: new (arr: Float32Array, size: number) => TowerAttribute;
  DynamicDrawUsage: unknown;
  Mesh: new (g: TowerGeometry, m: unknown) => TowerMesh;
  ShaderMaterial: new (o: Record<string, unknown>) => unknown;
  Color: new (c: string) => unknown;
  DoubleSide: unknown;
  FrontSide: unknown;
}

export const CIRCUIT_LEVELS = ['basic', 'standard', 'advanced', 'expert', 'max'];
const OUTLINE_STEP = 5;

export function outlineOf(level: string) {
  return levelSection(level).points.filter((_, i) => i % OUTLINE_STEP === 0).map((p) => [-p.y, p.x]);
}

export interface RoofRing { scale: number; y: number; up: number; slant: number }

export function roofProfile(roof: string, depth: number, flare: number): { rings: RoofRing[]; peak: number; slant: number } {
  const ring = (scale: number, y: number, up: number, slant = 0): RoofRing => ({ scale, y, up, slant });
  const foot = flare > 0 ? [ring(1 + flare, 0, 0), ring(1 + flare, 0, 0.35), ring(1, 0, 0.8)] : [ring(1, 0, 0)];
  const deep = roof === 'flat' ? 0 : depth;
  const slant = roof === 'shard' ? deep : 0;
  const tops: Record<string, RoofRing[]> = {
    spire: [ring(1, 1, -deep)],
    gem: [ring(1, 1, -0.55 * deep), ring(1 - Math.min(0.5, 0.4 * deep), 1, 0)],
    anvil: [ring(1, 1, -0.5 * deep), ring(1 + 0.28 * deep, 1, -0.5 * deep), ring(1 + 0.28 * deep, 1, 0)],
    shard: [ring(1, 1, 0, slant)],
    dome: [ring(1, 1, -deep), ring(0.92, 1, -0.6 * deep), ring(0.72, 1, -0.28 * deep), ring(0.42, 1, -0.08 * deep)],
  };
  const top = tops[roof] || [ring(1, 1, 0)];
  return { rings: [...foot, ...top], peak: -slant / 2, slant };
}

function towerShape(T: TowerThree, level: string, { roof, roofDepth, footFlare }: { roof: string; roofDepth: number; footFlare: number }) {
  const loop = outlineOf(level), count = loop.length;
  const { rings, peak, slant } = roofProfile(roof, roofDepth, footFlare);
  const position: number[] = [], normal: number[] = [], cap: number[] = [], hollow: number[] = [], lift: number[] = [], index: number[] = [];
  const out = loop.map((_, i) => {
    const prev = loop[(i + count - 1) % count], next = loop[(i + 1) % count], u = next[0] - prev[0], v = next[1] - prev[1], len = Math.hypot(u, v) || 1;
    return [v / len, -u / len];
  });
  const far = Math.max(...loop.map(([x, z]) => Math.hypot(x, z)));
  const upOf = (ring: RoofRing, x: number) => ring.up - ring.slant * (1 - x) / 2;
  const vertex = (x: number, y: number, z: number, way: number[], kind: number, hol: number, up: number) => {
    const len = Math.hypot(way[0], way[1], way[2]) || 1;
    position.push(x, y, z);
    normal.push(way[0] / len, way[1] / len, way[2] / len);
    cap.push(kind);
    hollow.push(hol);
    lift.push(up);
  };
  for (let band = 0; band + 1 < rings.length; band++) {
    const low = rings[band], high = rings[band + 1], base = position.length / 3;
    const wall = high.y > low.y, rise = high.up - low.up, grow = high.scale - low.scale;
    for (let i = 0; i <= count; i++) {
      const [x, z] = loop[i % count], [a, b] = out[i % count], h = Math.hypot(x, z) / far;
      const way = wall ? [a, 0, b] : rise ? [a * rise, -grow, b * rise] : [0, -Math.sign(grow), 0];
      for (const ring of [low, high]) vertex(x * ring.scale, ring.y, z * ring.scale, way, 0, h, upOf(ring, x));
    }
    for (let i = 0; i < count; i++) {
      const at = base + i * 2;
      index.push(at, at + 1, at + 2, at + 2, at + 1, at + 3);
    }
  }
  const last = rings[rings.length - 1];
  const center = position.length / 3;
  vertex(0, 1, 0, [-slant / 2, 1, 0], 1, 1, peak);
  for (let i = 0; i <= count; i++) {
    const [x, z] = loop[i % count], [a, b] = out[i % count], rise = slant ? 0 : Math.max(0, peak - last.up);
    vertex(x * last.scale, 1, z * last.scale, slant ? [-slant / 2, 1, 0] : [a * rise, 1, b * rise], 2, 1, upOf(last, x));
  }
  for (let i = 0; i < count; i++) index.push(center, center + 2 + i, center + 1 + i);
  const g = new T.InstancedBufferGeometry();
  g.setAttribute('position', new T.Float32BufferAttribute(position, 3));
  g.setAttribute('normal', new T.Float32BufferAttribute(normal, 3));
  g.setAttribute('cap', new T.Float32BufferAttribute(cap, 1));
  g.setAttribute('hol', new T.Float32BufferAttribute(hollow, 1));
  g.setAttribute('up', new T.Float32BufferAttribute(lift, 1));
  g.setIndex(index);
  return g;
}

const VERTEX = `attribute vec4 iPlace; attribute vec3 iColor; attribute vec4 iRun, iState; attribute float cap, hol, up;
  varying vec3 vC, vN, vV; varying vec4 vR, vS; varying vec2 vPos; varying float vCap, vHol, vY, vH;
  void main(){ vC=iColor; vR=iRun; vS=iState; vPos=position.xz; vCap=cap; vHol=hol; vN=normal; vH=iPlace.w; vY=clamp(position.y*vH+up*iPlace.z,0.0,vH);
    vec3 p=vec3(position.x*iPlace.z,vY,position.z*iPlace.z)+vec3(iPlace.x,0.0,iPlace.y); vV=cameraPosition-p;
    gl_Position=projectionMatrix*viewMatrix*vec4(p,1.0); if(vH<0.05) gl_Position=vec4(2.0,2.0,2.0,1.0); }`;

const HEAD = `uniform float uLight, uEdgeMix, uLine, uFacet; uniform vec3 uPaper;
  varying vec3 vC, vN, vV; varying vec4 vR, vS; varying vec2 vPos; varying float vCap, vHol, vY, vH;
  const float FL=${BLOCK_HEIGHT.toFixed(1)};
  float ln(float d, float w){ return 1.0-smoothstep(w-0.6,w+0.6,d); }
  void main(){ vec3 n=normalize(vN), v=normalize(vV); bool roof=vCap>0.5, cumul=vS.y>0.5; float up=vY/max(vH,0.01), fy=max(fwidth(vY),1e-4), face=abs(dot(n,v));
    float shade=roof?1.0:0.42+0.58*max(0.0,dot(n,normalize(vec3(-0.80,0.0,0.60)))); shade*=roof?1.0:mix(0.62,1.0,smoothstep(0.62,0.98,vHol));
    float rim=roof?ln((vCap-1.0>0.0?(2.0-vCap)/max(fwidth(vCap),1e-5):99.0),1.2*uLine):0.0;
    float ring=cumul&&roof?ln(abs(vCap-1.55)/max(fwidth(vCap),1e-5),1.1):0.0;
    float hatch=cumul&&!roof?smoothstep(0.25,0.55,sin(6.0*atan(vPos.y,abs(vPos.x)+abs(vPos.y)>1e-4?vPos.x:1.0)+vY*0.9)):0.0;
    float foot=roof?0.0:ln(vY/fy,1.1*uLine), turn=roof?0.0:smoothstep(0.34,0.12,face), y=vY/FL, count=max(1.0,ceil(vH/FL-0.01)), k=min(floor(y),count-1.0), joint=roof||cumul?0.0:ln(min(fract(y),1.0-fract(y))/max(fwidth(y),1e-5),0.8)*(1.0-smoothstep(0.12,0.4,fwidth(y))); if(vY<0.3||vH-vY<0.3) joint=0.0;
    vec3 white=vec3(1.0), col;`;

const GLASS = `
    float e=max(max(max(rim,ring*0.85),foot),max(turn*0.9,roof?0.0:max(joint*0.22,hatch*0.28))), a=mix(uLight>0.5?0.13:0.10,uLight>0.5?0.95:0.85,e);
    vec3 line=uLight>0.5?mix(vC,vec3(0.25,0.28,0.33),0.35):mix(vC,white,0.35); col=mix(uLight>0.5?vC:vC*0.55,line,e);
    { float f=vS.x*0.92*(1.0-e); col=mix(col,uLight>0.5?mix(vC,white,0.72):white,f); a=mix(a,1.0,vS.x*0.8); }
    col=mix(col,uPaper,vS.z*0.80); a*=1.0-0.6*vS.z;`;

const SOLID = `
    float work=vR.z; vec3 base=uLight>0.5?vC*(0.60+0.40*shade)*(0.94+0.12*up):vC*shade*(0.60+0.40*up);
    vec3 rest=uLight>0.5?mix(base,uPaper,0.14):base*0.62; vec3 lit=uLight>0.5?base:mix(base*1.18,white,0.04+0.12*up*up); if(roof&&uLight<0.5) lit=mix(vC,white,0.22);
    float lev=vR.x, d=(vR.y>0.0?lev-y:y-lev), here=vS.w*step(0.0,lev)*step(abs(k-floor(lev)),0.5)*(roof?0.0:1.0), trail=roof?0.0:exp(-max(0.0,d)*0.55)*step(0.0,d), ahead=d<0.0?1.0:0.0;
    lit*=1.0-0.24*ahead*(roof?0.0:1.0); lit=mix(lit,white,(uLight>0.5?0.22:0.30)*trail);
    col=mix(rest,lit,work); col*=1.0-(uLight>0.5?0.30:0.34)*joint;
    col=mix(col,uLight>0.5?mix(col,uPaper,0.34):col*0.65,hatch*0.72);
    col=mix(col,white,here*(uLight>0.5?0.80:0.74)*(0.80+0.20*shade)); if(roof){ float t=work*step(count-1.0,floor(lev))*step(floor(lev),count-0.5); col=mix(col,white,t*(uLight>0.5?0.22:0.50)); }
    col=mix(col,white,(roof?0.0:1.0)*step(k,0.5)*vR.w*(uLight>0.5?0.75:0.8));
    col=mix(col,uLight>0.5?mix(vC,white,0.72):white,vS.x*0.92);
    float e=max(max(rim,ring*0.85),max(foot*(0.7+0.3*vR.w),turn*(uLight>0.5?0.75+0.25*vR.w*step(k,0.5):0.0))); vec3 edge=uLight>0.5?vC*0.52:mix(vC,white,0.45);
    col=mix(col,edge,e*(uLight>0.5?0.9:0.55)*(uLight>0.5?1.0:max(0.45,work))); float a=1.0;
    col=mix(col,edge,uEdgeMix*max(rim,foot));
    col=mix(col,uPaper,vS.z*0.80);`;

const FACETS = `
    if(uFacet>0.5){ if(roof) col*=0.52+0.74*clamp(dot(n,normalize(vec3(-0.62,0.70,0.36))),0.0,1.0); else if(n.y>0.2) col=mix(col,white,0.30*n.y); }`;

const fragment = (glass: boolean) => `${HEAD}${glass ? GLASS : SOLID}${FACETS}
    gl_FragColor=vec4(col,a);
    #include <colorspace_fragment>
  }`;

function each(T: TowerThree, g: TowerGeometry, name: string, values: number[], size: number) {
  const attribute = new T.InstancedBufferAttribute(new Float32Array(values), size);
  attribute.setUsage(T.DynamicDrawUsage);
  g.setAttribute(name, attribute);
}

// items: all of the same level.
export type TowerSkin = typeof PLAIN_SKIN;

export function circuitTowers(T: TowerThree, items: CircuitTower[], { glass, light, paper, skin = PLAIN_SKIN }: { glass: boolean; light: boolean; paper: string; skin?: TowerSkin }): TowerMesh {
  const g = towerShape(T, items[0].level, skin);
  each(T, g, 'iPlace', items.flatMap((s) => [s.x, s.z, s.r, s.h]), 4);
  each(T, g, 'iColor', items.flatMap((s) => [s.color.r, s.color.g, s.color.b]), 3);
  each(T, g, 'iRun', items.flatMap(runOf), 4);
  each(T, g, 'iState', items.flatMap(stateOf), 4);
  g.instanceCount = items.length;
  const mesh = new T.Mesh(g, new T.ShaderMaterial({
    uniforms: {
      uLight: { value: light ? 1 : 0 }, uPaper: { value: new T.Color(paper) },
      uEdgeMix: { value: skin.towerEdgeMix }, uLine: { value: skin.towerLine }, uFacet: { value: skin.roof === 'flat' ? 0 : 1 },
    },
    vertexShader: VERTEX, fragmentShader: fragment(glass),
    transparent: glass, depthWrite: !glass, side: glass ? T.DoubleSide : T.FrontSide,
  }));
  mesh.frustumCulled = false;
  mesh.renderOrder = glass ? 6 : 3;
  mesh.raycast = () => {};
  return mesh;
}

// items: those the mesh was made of, in the same order.
export function moveCircuitTowers(mesh: TowerMesh, items: CircuitTower[]) {
  const { iPlace, iRun, iState } = mesh.geometry.attributes;
  items.forEach((s, i) => {
    set(iPlace, i * 4, s.x);
    set(iPlace, i * 4 + 1, s.z);
    set(iPlace, i * 4 + 3, s.h);
    runOf(s).forEach((value, k) => set(iRun, i * 4 + k, value));
    stateOf(s).forEach((value, k) => set(iState, i * 4 + k, value));
  });
}

function set(attribute: TowerAttribute, at: number, value: number) {
  if (Math.abs(attribute.array[at] - value) < 0.001) return;
  attribute.array[at] = value;
  attribute.needsUpdate = true;
}

function runOf(s: CircuitTower) {
  const work = s.work ?? (s.band > -9);
  return [s.band, s.way, work ? 1 : 0, s.white];
}

function stateOf(s: CircuitTower) {
  const bandAlpha = s.bandAlpha ?? (s.band > -9 ? 1 : 0);
  return [s.flash, s.cumulative ? 1 : 0, s.dimmed ? 1 : 0, bandAlpha];
}

interface ColorLike { r: number; g: number; b: number; lerp(c: ColorLike, a: number): ColorLike }
interface ThreeLike {
  Color: new (c: unknown) => ColorLike;
  InstancedBufferGeometry: new () => {
    setAttribute(name: string, attr: unknown): void;
    setIndex(idx: number[]): void;
    instanceCount: number;
  };
  Float32BufferAttribute: new (arr: number[], size: number) => unknown;
  InstancedBufferAttribute: new (arr: Float32Array, size: number) => unknown;
  ShaderMaterial: new (opts: unknown) => unknown;
  Mesh: new (g: unknown, m: unknown) => {
    renderOrder: number;
    frustumCulled: boolean;
    raycast: () => void;
  };
  FrontSide: unknown;
  DoubleSide: unknown;
  AdditiveBlending: unknown;
  NormalBlending: unknown;
}

const glowAttr = (T: ThreeLike, g: ReturnType<ThreeLike['InstancedBufferGeometry']['prototype']['constructor']>, name: string, values: number[], size: number) =>
  g.setAttribute(name, new T.InstancedBufferAttribute(new Float32Array(values), size));

function still(mesh: { renderOrder: number; frustumCulled: boolean; raycast: () => void }) {
  mesh.frustumCulled = false;
  mesh.raycast = () => {};
  return mesh;
}

// `add`: whether lights add up
export function glows(
  T: ThreeLike,
  items: { x: number; y: number; z: number; size: number; flat: boolean; color: { r: number; g: number; b: number }; opacity: number }[],
  add: boolean,
) {
  const g = new T.InstancedBufferGeometry();
  g.setAttribute('position', new T.Float32BufferAttribute([-1, -1, 0, 1, -1, 0, 1, 1, 0, -1, 1, 0], 3));
  g.setIndex([0, 1, 2, 0, 2, 3]);
  glowAttr(T, g, 'iPlace', items.flatMap((s) => [s.x, s.y, s.z, s.flat ? -s.size : s.size]), 4);
  glowAttr(T, g, 'iColor', items.flatMap((s) => [s.color.r, s.color.g, s.color.b, s.opacity]), 4);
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
