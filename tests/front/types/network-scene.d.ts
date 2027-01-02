import type {
  UiOverviewGuest, UiOverviewHuman, UiOverviewResponse, UiOverviewSession,
  UiOverviewTeam, UiOverviewTeamRef, UiOverviewThread, UiOverviewThresholds,
} from './api.generated.js';
import type { humanPresenceLine } from '../../../web/js/participants/human-presence-pure.ts';
import type { createSceneLoop, createSwipe, RebuildState } from '../../../web/js/network/network-scene-state-pure.ts';
import type { layoutG5 } from '../../../web/js/network/network-g5-layout-pure.ts';
import type { Sharing } from '../../../web/js/network/network-g5-measures-pure.ts';
import type { keptName } from '../../../web/js/network/network-tap-pure.ts';

// Served session augmented with aggregated "N ended" count and replayed state.
export type NodeSession = UiOverviewSession & {
  agrege?: { n: number };
  __then?: {
    works: boolean;
    pct?: number | null;
    context?: number | null;
    tokens?: number | null;
    unborn?: boolean;
  };
  __inOpenSharedThread?: boolean;
};

export type NodeHuman = Partial<UiOverviewHuman> & Partial<UiOverviewGuest> & {
  handle: string;
  invite?: boolean;
  teammate?: boolean;
  display_name?: string | null;
  teamThreadIds?: number[];
  has_machine?: boolean;
  teams?: UiOverviewTeamRef[] | null;
  presence?: Parameters<typeof humanPresenceLine>[0];
  last_message_at?: string | null;
  last_message_since_s?: number | null;
};

export type NetworkOverview = Omit<UiOverviewResponse, 'teams'> & {
  teams?: Array<UiOverviewTeam & { organization_name?: string }> | null;
};

export interface SceneVector3 {
  x: number;
  y: number;
  z: number;
  set(x: number, y: number, z: number): SceneVector3;
  setScalar(s: number): SceneVector3;
  clone(): SceneVector3;
  copy(v: SceneVector3): SceneVector3;
  sub(v: SceneVector3): SceneVector3;
  add(v: SceneVector3): SceneVector3;
  addScaledVector(v: SceneVector3, s: number): SceneVector3;
  multiplyScalar(s: number): SceneVector3;
  normalize(): SceneVector3;
  dot(v: SceneVector3): number;
  distanceTo(v: SceneVector3): number;
  project(cam: SceneCamera): SceneVector3;
  applyQuaternion(q: unknown): SceneVector3;
  setFromMatrixColumn(m: unknown, index: number): SceneVector3;
}

export interface SceneColor {
  set(c: string | number | SceneColor): SceneColor;
  getHSL(target: { h: number; s: number; l: number }): { h: number; s: number; l: number };
  lerp(color: SceneColor, alpha: number): SceneColor;
}

export interface SceneTexture {
  dispose(): void;
  userData?: { partage?: boolean; [key: string]: unknown };
  colorSpace?: unknown;
  anisotropy?: number;
}

export interface SceneGeometry {
  dispose(): void;
  rotateX(angle: number): SceneGeometry;
  setFromPoints(pts: SceneVector3[]): SceneGeometry;
  setAttribute?(name: string, attr: unknown): SceneGeometry;
}

export interface SceneMaterial {
  color: SceneColor;
  opacity: number;
  visible?: boolean;
  transparent?: boolean;
  depthWrite?: boolean;
  depthTest?: boolean;
  map?: SceneTexture | null;
  dashSize?: number;
  gapSize?: number;
  rotation?: number;
  needsUpdate?: boolean;
  blending?: unknown;
  userData?: { fonduBase?: number; fonduPose?: number; lotted?: boolean; [key: string]: unknown };
  dispose(): void;
  clone?: () => SceneMaterial;
}

export interface SceneDashedMaterial extends SceneMaterial {
  dashSize: number;
  gapSize: number;
}

export interface SceneObject3D {
  visible: boolean;
  renderOrder: number;
  position: SceneVector3;
  rotation: { x: number; y: number; z: number };
  scale: SceneVector3;
  children: SceneObject3D[];
  matrixAutoUpdate?: boolean;
  userData: Record<string, unknown>;
  geometry?: SceneGeometry;
  material?: SceneMaterial;
  isSprite?: boolean;
  isLineSegments?: boolean;
  isMesh?: boolean;
  center: { set(x: number, y: number): void };
  raycast: () => void;
  add(...objs: SceneObject3D[]): SceneObject3D;
  remove(...objs: SceneObject3D[]): SceneObject3D;
  traverse(cb: (obj: SceneObject3D) => void): void;
  updateMatrixWorld?: (force?: boolean) => void;
  __rest?: string;
  __done?: string | null;
}

export interface SceneRenderObject extends SceneObject3D {
  material: SceneMaterial;
}

export interface SceneCamera {
  fov: number;
  aspect: number;
  position: SceneVector3;
  quaternion: unknown;
  matrixWorld: unknown;
  updateProjectionMatrix(): void;
  updateMatrixWorld(force?: boolean): void;
  getWorldDirection(target: SceneVector3): SceneVector3;
  lookAt(target: SceneVector3): void;
}

export interface SceneControls {
  target: SceneVector3;
  autoRotate: boolean;
  minPolarAngle: number;
  maxPolarAngle: number;
  enableDamping: boolean;
  dampingFactor: number;
  addEventListener(type: string, fn: () => void): void;
}

export interface SceneFog {
  base?: number;
  density: number;
}

export interface SceneThreeScene {
  background: unknown;
  fog: SceneFog | null;
  add(...objs: SceneObject3D[]): void;
  remove(...objs: SceneObject3D[]): void;
}

export interface SceneRenderer {
  domElement?: HTMLCanvasElement;
  setPixelRatio?(r: number): void;
  dispose?(): void;
  forceContextLoss?(): void;
}

export interface SceneComposer {
  renderTarget1: { samples: number };
  renderTarget2: { samples: number };
  addPass(pass: ScenePass): void;
}

export interface ScenePass {
  enabled?: boolean;
  strength?: number;
  radius?: number;
  threshold?: number;
}

export interface SceneForceGraph {
  showNavInfo(show: boolean): SceneForceGraph;
  nodeLabel(fn: () => string): SceneForceGraph;
  linkLabel(fn: () => string): SceneForceGraph;
  backgroundColor(color: string): SceneForceGraph;
  width(w: number): SceneForceGraph;
  height(h: number): SceneForceGraph;
  renderer?: () => SceneRenderer;
  postProcessingComposer(): SceneComposer;
  nodeThreeObject(fn: (node: SceneNode) => SceneObject3D): SceneForceGraph;
  nodeThreeObjectExtend(extend: boolean): SceneForceGraph;
  linkVisibility(v: boolean): SceneForceGraph;
  linkCurvature(c: number): SceneForceGraph;
  onEngineStop(fn: () => void): SceneForceGraph;
  cooldownTicks(n: number): SceneForceGraph;
  onNodeDrag(fn: (node?: SceneNode | null) => void): SceneForceGraph;
  onNodeDragEnd(fn: (node?: SceneNode | null) => void): SceneForceGraph;
  camera(): SceneCamera;
  cameraPosition(
    pos: { x: number; y: number; z: number },
    lookAt?: { x: number; y: number; z: number },
    ms?: number,
  ): SceneForceGraph;
  controls(): SceneControls;
  scene(): SceneThreeScene;
  pauseAnimation(): void;
  resumeAnimation?(): void;
  _destructor?: () => void;
  enableNodeDrag(enable: boolean): SceneForceGraph;
  enablePointerInteraction(enable: boolean): SceneForceGraph;
  graphData(): { nodes: SceneNode[]; links?: SceneLink[] };
  d3ReheatSimulation?(): void;
  refresh?(): void;
}

export interface SceneThreeNamespace {
  Vector2: new (x?: number, y?: number) => unknown;
  Vector3: new (x?: number, y?: number, z?: number) => SceneVector3;
  Color: new (c?: string | number) => SceneColor;
  Group: new () => SceneObject3D;
  Mesh: new (geo: SceneGeometry, mat: SceneMaterial) => SceneRenderObject;
  Sprite: new (mat: SceneMaterial) => SceneRenderObject;
  Line: new (geo: SceneGeometry, mat: SceneMaterial) => SceneRenderObject;
  LineSegments: new (geo: SceneGeometry, mat: SceneMaterial) => SceneRenderObject;
  GridHelper: new (size: number, divisions: number, c1: string | number, c2: string | number) => SceneRenderObject;
  PlaneGeometry: new (w: number, h: number) => SceneGeometry;
  CircleGeometry: new (r: number, segs?: number) => SceneGeometry;
  RingGeometry: new (inner: number, outer: number, segs?: number) => SceneGeometry;
  TorusGeometry: new (r: number, tube: number, radialSegs?: number, tubularSegs?: number) => SceneGeometry;
  BufferGeometry: new () => SceneGeometry;
  MeshBasicMaterial: new (opts?: Record<string, unknown>) => SceneMaterial;
  SpriteMaterial: new (opts?: Record<string, unknown>) => SceneMaterial;
  LineBasicMaterial: new (opts?: Record<string, unknown>) => SceneMaterial;
  LineDashedMaterial: new (opts?: Record<string, unknown>) => SceneDashedMaterial;
  DoubleSide: unknown;
}

export interface SceneVendor3D {
  THREE: SceneThreeNamespace;
  ForceGraph3D: (opts?: Record<string, unknown>) => (host: HTMLElement) => SceneForceGraph;
  UnrealBloomPass: new (res: unknown, strength: number, radius: number, threshold: number) => ScenePass;
  OutputPass: new () => ScenePass;
}

export interface SceneGeometries {
  socle?: SceneGeometry;
  sph?: SceneGeometry;
  colonne?: SceneGeometry;
  colonneAretes?: SceneGeometry;
  [key: string]: SceneGeometry | undefined;
}

export interface SceneNode {
  id: string;
  x?: number;
  y?: number;
  z?: number;
  vx?: number;
  vy?: number;
  vz?: number;
  fx?: number | null;
  fy?: number | null;
  fz?: number | null;
  sess?: NodeSession | null;
  fil?: (UiOverviewThread & { partage?: UiOverviewThread['sharing']; __viv?: number; __temp?: number }) | null;
  humain?: NodeHuman | null;
  invite?: boolean;
  teammate?: boolean;
  peerName?: string | null;
  has_machine?: boolean;
  msgs?: number;
  teams?: UiOverviewTeamRef[];
  presence?: Parameters<typeof humanPresenceLine>[0];
  last_message_at?: string | null;
  last_message_since_s?: number | null;
  __rank?: number;
  /** Leads its whole project; worked most of the last hour. */
  __head?: boolean;
  __busy?: boolean;
  __absent?: boolean;
  __lit?: boolean;
  __width?: number;
  __vol?: number | null;
  __b2Shared?: boolean;
  __humanWrote?: boolean;
  __inOpenSharedThread?: boolean;
  __g5?: { x: number; y: number; z: number };
  __threeObj?: SceneObject3D;
}

export interface SceneLink {
  source: SceneNode;
  target: SceneNode;
  __tid?: number;
  __code?: string;
  __hum?: string;
  __lineObj?: SceneObject3D;
  membre?: boolean;
  msgs?: number;
  recents?: number;
  series?: number[] | null;
}

export interface VizExtra {
  obj: SceneRenderObject;
  k?: number;
}

export interface VizUnit {
  objets: SceneObject3D[];
  poser: (y: number, head: number, H: number, t: number, working: boolean) => void;
  peindre: (c: string, working: boolean, dim: boolean, off: boolean, bare?: boolean) => void;
}

export interface AgentViz {
  n: SceneNode;
  grp?: SceneObject3D;
  ne?: number | null;
  faded?: boolean;
  veiled?: boolean;
  sph: SceneRenderObject;
  halo: SceneRenderObject;
  extras?: VizExtra[];
  base: number;
  dim: boolean;
  colonne?: SceneRenderObject | null;
  aretes?: SceneRenderObject | null;
  socle?: SceneRenderObject | null;
  unite?: VizUnit | null;
  colArmature?: { base: SceneRenderObject; cap: SceneRenderObject } | null;
  look: string;
  travaille?: boolean;
  jobDeFond?: boolean;
  etatPeint?: string | null;
}

export interface HumanViz {
  n: SceneNode;
  grp?: SceneObject3D;
  ne?: number | null;
  faded?: boolean;
  veiled?: boolean;
  sph: SceneRenderObject;
  ring: SceneRenderObject;
  halo: SceneRenderObject;
  extras?: VizExtra[];
  pbr: boolean;
  base: number;
  dim: boolean;
}

export interface ThreadViz {
  n: SceneNode;
  grp?: SceneObject3D;
  ne?: number | null;
  faded?: boolean;
  veiled?: boolean;
  faces: SceneRenderObject;
  edges: SceneRenderObject;
  extras?: VizExtra[];
  anneauH?: SceneRenderObject | null;
  gleam?: SceneRenderObject | null;
  base: number;
  dim: boolean;
  state: string | null;
  clos: boolean | null;
  heartCol?: string;
  opE?: number;
  opF?: number;
  rTarget?: number;
  tirets?: number;
  look?: string;
  labelEl?: SceneTagElement | null;
}

export type SceneG5Layout = ReturnType<typeof layoutG5>;
export type SceneIslandLayout = SceneG5Layout['islands'][number];
export type SceneLoop = ReturnType<typeof createSceneLoop>;
export type SceneSwipe = ReturnType<typeof createSwipe>;

export interface ScenePlateIsland {
  il: SceneIslandLayout;
  grp: SceneObject3D;
  ground: SceneObject3D;
  built: SceneIslandLayout;
  opacities: Array<[SceneMaterial, number]>;
  plaque: SceneRenderObject;
  onScreen?: { g: number; d: number; h2: number; b: number } | null;
  sieveFade?: number;
  w: number;
  h: number;
  piece?: string;
  perimeter?: undefined;
}

export interface SceneFloorIsland {
  il?: null;
  grp: SceneObject3D;
  onScreen?: null;
  sieveFade?: undefined;
  plaque?: undefined;
  w?: undefined;
  h?: undefined;
  ground?: undefined;
  built?: undefined;
  opacities?: undefined;
  piece?: string;
  perimeter?: { showTeams: boolean; showOrg: boolean };
}

export type SceneIsland = ScenePlateIsland | SceneFloorIsland;

export interface SceneRegleG5 {
  grp: SceneObject3D;
  els: Array<HTMLElement & { __y?: number }>;
  x: number;
  z: number;
}

export interface SceneEnvelopeDepot {
  grp: SceneObject3D;
  rings: SceneObject3D[];
  el?: SceneTagElement | null;
}

export type SceneTagElement = HTMLElement & {
  __w?: number;
  __h?: number;
  __slot?: number;
  __on?: boolean;
  __off?: boolean;
  __look?: string;
  __tie?: string;
  __at?: { x: number; b: number; box: { g: number; d: number; h2: number; b: number } } | null;
};

export interface KeptView {
  position: { x: number; y: number; z: number };
  target: { x: number; y: number; z: number };
  userMoved: boolean;
}

export interface CurveReadState {
  readAt: number;
  inFlight: boolean;
}

export interface SceneEllipse {
  repo: string;
  cx: number;
  cy: number;
  rx: number;
  ry: number;
}

export interface NetworkSceneCtx {
  loadNetwork: (opts?: unknown) => Promise<void>;
  renderNetwork: () => void;
  hlRow: (node: unknown) => void;
  openOvSheet: (id: number) => void;
  openOvSessionSheet: (sid: number | null | undefined) => void;
  doOpenDrawer: (what: string) => void;
  noteRecentUnread: (parts: readonly string[] | null | undefined) => void;
}

export interface NetworkGraph {
  ok: boolean | null;
  G: SceneForceGraph | null;
  V: SceneVendor3D | null;
  geo: SceneGeometries | null;
  octaEdges: SceneGeometry | null;
  boucle: SceneLoop | null;
  nodes: Map<string, SceneNode>;
  links: Map<string, SceneLink>;
  aviz: Map<string, AgentViz>;
  hviz: Map<string, HumanViz>;
  tviz: Map<string, ThreadViz>;
  find: (number: number | null | undefined, code: string | null | undefined) => { s: NodeSession; node: SceneNode } | undefined;
  byHum: Map<string, { x: NodeHuman; node: SceneNode }>;
  hoverNode: SceneNode | null;
  hoverLink: SceneLink | null;
  rotT: ReturnType<typeof setTimeout> | null;
  thr: Partial<UiOverviewThresholds> | null;
  nmax: number;
  longue: boolean;
  permanentes: Set<string> | null;
  decision: RebuildState;
  differe: boolean;
  dernierOv: NetworkOverview | null;
  idsConnus: Set<string> | null;
  nouveaux: Set<string>;
  lkeysConnus: Set<string>;
  epingles: Set<string>;
  mobiles: Set<string>;
  bloom?: ScenePass;
  output?: ScenePass;
  framed?: boolean;
  framedDistance?: number;
  cadrageProvisoire?: boolean;
  elevationDue?: boolean;
  glissement?: SceneSwipe;
  dragging?: boolean;
  userMoved?: boolean;
  interacting?: boolean;
  legendDepotsSig?: string | null;
  icones?: Map<string, SceneTexture>;
  anneauH?: Map<string, SceneGeometry>;
  geoCol?: SceneGeometry;
  depots?: Map<string, SceneEnvelopeDepot>;
  iles?: SceneIsland[];
  ilesSig?: string | null;
  ilesStyle?: string | null;
  b2Model?: Sharing | null;
  b2Badges?: Array<{ sprite: SceneObject3D; w: number; h: number }>;
  b2OrgEl?: HTMLElement | null;
  g5?: SceneG5Layout;
  g5End?: () => SceneG5Layout;
  g5Memory?: SceneG5Layout['memory'] | null;
  g5T?: ReturnType<typeof setTimeout>;
  decayT?: ReturnType<typeof setTimeout>;
  repoTints?: Map<string, string>;
  dernieresSessions?: UiOverviewSession[];
  host?: HTMLElement | null;
  hostSize?: { w: number; h: number } | null;
  sceneEls?: Element[];
  keptView?: KeptView | null;
  sig?: string;
  redim?: boolean;
  fondT?: ReturnType<typeof setTimeout>;
  fitT?: ReturnType<typeof setTimeout>;
  placesT?: ReturnType<typeof setTimeout>;
  bCadrer?: HTMLElement | null;
  labelLayer?: HTMLElement | null;
  labels?: Map<string, SceneTagElement>;
  hlNode?: SceneNode | null;
  circuitChoice?: SceneNode | null;
  nbrs?: Set<string> | null;
  hoverRepo?: string | null;
  lastEllipses?: SceneEllipse[];
  tidyGlide?: boolean | null;
  tidyEnded?: number;
  hoverAt?: { x: number; y: number; node: SceneNode } | null;
  nameRead?: ReturnType<typeof keptName>['read'];
  curvesRead?: CurveReadState;
  dayCurvesRead?: CurveReadState;
  courbes?: Map<number, number[]>;
  courbesJour?: { series: Map<number, number[]>; debutMs: number };
  circuitLines?: unknown[];
  rawOv?: NetworkOverview | null;
  humans?: Array<{ threads?: Array<{ thread_id?: number | null }> }>;
  humains?: Array<UiOverviewHuman & { teamThreadIds?: number[] }>;
  circuitTallest?: number;
  seats?: SceneG5Layout['seats'];
  pastSeats?: { from?: SceneG5Layout['seats']; seats?: SceneG5Layout['seats'] };
  layersChanged?: boolean;
  away?: { read: boolean } | null;
  donneesNeuves?: boolean;
  decor?: SceneObject3D[];
}
