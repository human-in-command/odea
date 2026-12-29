import { circuitGround } from './network-circuit-tracks.ts';
import { releaseLater } from './network-release.ts';
import { $, h } from '../core/core.ts';
import { DA, makeIsland } from './network-style.ts';
import { G5, NO_REPOSITORY } from './network-g5-pure.ts';
import { activeLayers } from './network-links.ts';
import { drawPerimeter } from './network-perimeter.ts';
import { editorialSilverMat } from './network-metal.ts';
import { fadeIsland, islandTexture, plateTexture } from './network-plates.ts';
import { graph as sharedGraph } from './network-graph.ts';
import { nodeVisibleUnderLayers } from '../threads/share-pure.ts';
import { paletteScene } from './network-palette.ts';
import { rendered } from './network-renders.ts';
import { reposTints } from './network-g5-facts.ts';
import { sieve } from './network-sieve.ts';
import { tp } from '../i18n/i18n-pure.ts';
import { t as tr } from '../i18n/i18n.ts';
import type {
  NetworkGraph, SceneG5Layout, SceneIsland, SceneIslandLayout, SceneMaterial,
  SceneObject3D, ScenePlateIsland, SceneThreeScene, SceneVendor3D,
} from '../../../tests/front/types/network-scene.ts';

const graph: NetworkGraph = sharedGraph;

const da: { piste: string; sol: string; solY: number; disqueIle: [number, number]; bordIle: [number, number] } = DA;

function discardGround(grp: SceneObject3D): void {
  graph.G!.scene().remove(grp);
  grp.traverse((x: SceneObject3D) => {
    if (x.geometry) x.geometry.dispose();
    if (x.material) {
      if (x.material.map && !(x.material.map.userData && x.material.map.userData.partage)) x.material.map.dispose();
      releaseLater(x.material);
    }
  });
}

function glideIslands(d: SceneG5Layout): void {
  const byRepo = new Map(d.islands.map((island) => [island.repo, island]));
  for (const o of graph.iles || []) {
    const island = o.il && byRepo.get(o.il.repo);
    if (!island) continue;
    const k = island.R / o.built.R;
    o.piece = '';
    o.ground.scale.set(k, 1, k);
    o.ground.position.set(island.x - k * o.built.x, 0, island.z - k * o.built.z);
    o.il = island;
    fadeIsland(o.opacities, island.fade);
  }
  const circles = (graph.iles || []).find((o) => o.perimeter);
  if (!circles || !d.b2 || !graph.iles) return;
  discardGround(circles.grp);
  const idx = graph.iles.indexOf(circles);
  if (idx >= 0) graph.iles.splice(idx, 1);
  graph.b2Badges = [];
  drawPerimeter(d.b2, Boolean(circles.perimeter?.showTeams), Boolean(circles.perimeter?.showOrg));
}

interface IslandCtx {
  V: SceneVendor3D;
  scene: SceneThreeScene;
  P: ReturnType<typeof paletteScene>;
  basic: (o: Record<string, unknown>) => SceneMaterial;
  neutral: <T extends SceneObject3D>(o: T) => T;
}

function drawIsland(c: IslandCtx, island: SceneIslandLayout, tints: Map<string, string>, k: number): void {
  const { V, scene, P, basic, neutral } = c;
  const col = tints.get(island.repo) || P.gris;
  const grp = new V.THREE.Group();
  const shapes = makeIsland(V.THREE as unknown as Parameters<typeof makeIsland>[0], island as unknown as Parameters<typeof makeIsland>[1], col, islandTexture as unknown as Parameters<typeof makeIsland>[3], P.additif) as SceneObject3D[] | null;
  const ti = island.working ? 0 : 1;
  // Dim dark-mode ground discs and desaturate warm hues so resting columns stay legible.
  const fill = rendered().city && !P.clair ? 0.4 : 1.5;
  const floorTint = new V.THREE.Color(col);
  if (rendered().city && !P.clair) {
    const hue = floorTint.getHSL({ h: 0, s: 0, l: 0 }).h * 2 * Math.PI;
    floorTint.lerp(new V.THREE.Color(P.gris), 0.8 * Math.max(0, 2 * Math.cos(hue - Math.PI / 6) - 1));
  }
  const round = !!rendered().circuit, ringed = round ? (circuitGround(V as unknown as Parameters<typeof circuitGround>[0], island, col, !!P.clair) as unknown as SceneObject3D[]).map(neutral) : null;
  const disk = shapes || ringed ? null : neutral(new V.THREE.Mesh(new V.THREE.CircleGeometry(island.R, 128),
    basic({ color: floorTint, opacity: Math.min(1, da.disqueIle[ti] * fill * k), map: islandTexture('verre') })));
  const edge = shapes || ringed ? null : neutral(new V.THREE.Mesh(new V.THREE.RingGeometry(island.R - da.bordIle[ti], island.R, 160),
    basic({ color: col, opacity: island.working ? 0.95 : 0.5, side: V.THREE.DoubleSide, forceSinglePass: true })));
  if (edge) { edge.rotation.x = -Math.PI / 2; edge.position.set(island.x, 0.4, island.z); edge.renderOrder = -1; }
  if (disk) { disk.rotation.x = -Math.PI / 2; disk.position.set(island.x, 0.2, island.z); disk.renderOrder = -2; }
  let metalRim: SceneObject3D | null = null;
  if (P.editorial && !round) {
    metalRim = neutral(new V.THREE.Mesh(
      new V.THREE.TorusGeometry(island.R, island.working ? 0.92 : 0.62, 14, 128),
      editorialSilverMat(V as unknown as Parameters<typeof editorialSilverMat>[0], { opacity: island.working ? 0.96 : 0.72, depthWrite: true }) as unknown as SceneMaterial,
    ));
    metalRim.rotation.x = -Math.PI / 2;
    metalRim.position.set(island.x, 0.55, island.z);
  }
  const plateLabel = island.repo === NO_REPOSITORY ? tp('core.no_repo') : island.repo;
  const deck = sieve.decks ? sieve.decks.get(island.repo) || 0 : island.working;
  const { t, W, H, px } = plateTexture(plateLabel, col, deck);
  const kp = G5.plateFont / px;
  const plate = neutral(new V.THREE.Sprite(new V.THREE.SpriteMaterial({ map: t, transparent: true,
    depthTest: false, depthWrite: false })));
  plate.center.set(0.5, 0);
  plate.scale.set(W * kp, H * kp, 1);
  plate.renderOrder = 10;
  const ground = new V.THREE.Group();
  if (ringed) ground.add(...ringed); else if (shapes) for (const o of shapes) ground.add(neutral(o)); else ground.add(disk!, edge!);
  if (metalRim) ground.add(metalRim);
  grp.add(ground, plate);
  const opacities: Array<[SceneMaterial, number]> = [];
  grp.traverse((x: SceneObject3D) => { if (x.material) opacities.push([x.material, x.material.opacity]); });
  fadeIsland(opacities, island.fade);
  scene.add(grp);
  (graph.iles ||= []).push({ il: island, grp, ground, built: island, opacities, plaque: plate, w: W * kp, h: H * kp });
}

function drawFloor(c: IslandCtx, extent: number): void {
  const { V, scene, P, neutral } = c;
  const floor = new V.THREE.Group(); scene.add(floor);
  const floorMode = da.sol;
  const floorY = da.solY || 0;
  if (floorMode === 'radar') {
    const segC = [];
    for (const k of [1.28]) {
      const rC = extent * k;
      for (let i = 0; i < 96; i++) {
        const a = (i / 96) * Math.PI * 2, b = ((i + 1) / 96) * Math.PI * 2;
        segC.push(
          new V.THREE.Vector3(Math.cos(a) * rC, floorY, Math.sin(a) * rC),
          new V.THREE.Vector3(Math.cos(b) * rC, floorY, Math.sin(b) * rC),
        );
      }
    }
    const circles = neutral(new V.THREE.LineSegments(
      new V.THREE.BufferGeometry().setFromPoints(segC),
      new V.THREE.LineBasicMaterial({ color: P.gris, transparent: true, opacity: P.clair ? 0.18 : 0.095, depthWrite: false }),
    ));
    circles.renderOrder = -3;
    floor.add(circles);
  } else if (floorMode === 'points') {
    const step = Math.max(26, Math.round(extent / 5.2));
    const rMax = extent * 1.45;
    const cross = [];
    const arm = 1.4;
    for (let x = -rMax; x <= rMax; x += step) {
      for (let z = -rMax; z <= rMax; z += step) {
        if (Math.hypot(x, z) > rMax) continue;
        cross.push(
          new V.THREE.Vector3(x - arm, floorY, z), new V.THREE.Vector3(x + arm, floorY, z),
          new V.THREE.Vector3(x, floorY, z - arm), new V.THREE.Vector3(x, floorY, z + arm),
        );
      }
    }
    const gPts = neutral(new V.THREE.LineSegments(
      new V.THREE.BufferGeometry().setFromPoints(cross),
      new V.THREE.LineBasicMaterial({ color: P.gris, transparent: true, opacity: P.clair ? 0.28 : 0.16, depthWrite: false }),
    ));
    gPts.renderOrder = -3;
    floor.add(gPts);
  } else if (floorMode === 'orbites') {
    for (const [k, op] of [[0.58, 0.09], [0.98, 0.11], [1.38, 0.07]]) {
      const rC = extent * k, ptsC = [];
      for (let i = 0; i <= 160; i++) {
        const a = (i / 160) * Math.PI * 2;
        ptsC.push(new V.THREE.Vector3(Math.cos(a) * rC, floorY, Math.sin(a) * rC));
      }
      const loop = neutral(new V.THREE.Line(
        new V.THREE.BufferGeometry().setFromPoints(ptsC),
        new V.THREE.LineBasicMaterial({ color: P.gris, transparent: true, opacity: P.clair ? op * 2 : op, depthWrite: false }),
      ));
      loop.renderOrder = -3;
      floor.add(loop);
    }
  } else if (floorMode === 'grille') {
    const grid = neutral(new V.THREE.GridHelper(extent * 3.1, 14, P.gris, P.gris));
    grid.material.transparent = true;
    grid.material.opacity = P.clair ? 0.18 : 0.075;
    grid.material.depthWrite = false;
    grid.renderOrder = -3;
    grid.position.y = floorY;
    floor.add(grid);
  }
  (graph.iles ||= []).push({ il: null, grp: floor });
}

function drawRule(c: IslandCtx, d: SceneG5Layout): void {
  const { V, scene, P, neutral } = c;
  const R = d.rule, seg = [new V.THREE.Vector3(0, 0, 0), new V.THREE.Vector3(0, R.base + R.hmax, 0)];
  for (const q of [0, 25, 50, 75, 100]) {
    const y = R.base + R.hmax * q / 100;
    seg.push(new V.THREE.Vector3(-4, y, 0), new V.THREE.Vector3(q % 50 ? 4 : 8, y, 0));
  }
  const rule = neutral(new V.THREE.LineSegments(new V.THREE.BufferGeometry().setFromPoints(seg),
    new V.THREE.LineBasicMaterial({ color: P.gris, transparent: true, opacity: 0.9 })));
  const grpR = new V.THREE.Group(); grpR.add(rule); grpR.position.set(R.x, 0, R.z); scene.add(grpR);
  const els: Array<HTMLElement & { __y?: number }> = [0, 50, 100].map((q) => {
    const el = h('span', { class: 'glabel g5-rule', text: `${q} %` }) as HTMLElement & { __y?: number };
    el.__y = R.base + R.hmax * q / 100;
    graph.labelLayer!.appendChild(el);
    return el;
  });
  const title = h('span', { class: 'glabel g5-rule titre' }, tr('net.ctx_l1'), h('br'), tr('net.ctx_l2')) as HTMLElement & { __y?: number };
  title.__y = R.base + R.hmax * 1.12;
  graph.labelLayer!.appendChild(title);
  els.push(title);
  graph.regleG5 = { grp: grpR, els, x: R.x, z: R.z };
}

export function updateIslands(): void {
  const V = graph.V!, scene = graph.G && graph.G.scene();
  if (!scene) return;
  const d = rendered().g5 ? graph.g5 : null;
  // Preserve last tint for emptied repositories that have no remaining sessions.
  if (!graph.repoTints) graph.repoTints = new Map();
  for (const [repo, col] of reposTints()) graph.repoTints.set(repo, col);
  const tints = graph.repoTints;
  const P = paletteScene();
  const layers = activeLayers(graph.dernierOv);
  const showProjects = !layers || nodeVisibleUnderLayers({ type: 'repo' }, layers);
  const showTeams = !layers || nodeVisibleUnderLayers({ type: 'team' }, layers);
  const showOrg = !layers || nodeVisibleUnderLayers({ type: 'organization' }, layers);
  const b2 = d && d.b2 ? d.b2 : null;
  const b2Sig = b2 ? [
    showTeams ? 1 : 0, showOrg ? 1 : 0,
    b2.organization ? b2.organization.name : '',
    ...b2.quarters.map((q) => `${q.id}:${q.name}`),
    ...b2.satellites.map((s) => s.id),
  ].join(',') : '';
  const b2Places = b2 ? [b2.myCircleR, b2.rIn, b2.rOut, b2.orgR, ...b2.quarters.flatMap((q) => [q.aStart * 100, q.aEnd * 100]),
    ...b2.satellites.flatMap((s) => [s.x, s.z, s.r])].map((x) => x.toFixed(1)).join(',') : '';
  const islands = d ? d.islands : [], common = d ? [P.version, rendered().city ? 1 : 0, da.piste, da.sol, d.floor, showProjects ? 1 : 0, sieve.decksSig].join('|') : '';
  const looks = (island: SceneIslandLayout) => [island.repo, island.working, tints.get(island.repo)].join(':');
  const spot = (island: SceneIslandLayout) => [island.x.toFixed(1), island.z.toFixed(1), island.R.toFixed(1), island.fade ?? 1].join(':');
  const style = d ? [common, b2Sig, ...islands.map(looks)].join('|') : '';
  const sig = d ? [style, b2Places, ...islands.map(spot), d.rule.x.toFixed(1), d.rule.z.toFixed(1)].join('|') : '';
  if (graph.ilesSig === sig) return;
  graph.ilesSig = sig;
  if (d && d.gliding && graph.ilesStyle === style) { glideIslands(d); return; }
  graph.ilesStyle = style;
  // Reuse unchanged islands across replay steps instead of rebuilding every frame.
  const pieceOf = (island: SceneIslandLayout) => [common, looks(island), spot(island)].join('|');
  const wanted = new Set(showProjects ? islands.map(pieceOf) : []);
  const kept: Map<string, ScenePlateIsland> = new Map();
  for (const o of graph.iles || []) if (o.piece && wanted.has(o.piece)) kept.set(o.piece, o as ScenePlateIsland); else discardGround(o.grp);
  const standing: SceneIsland[] = graph.iles = [];
  if (graph.b2OrgEl) { graph.b2OrgEl.remove(); graph.b2OrgEl = null; }
  graph.b2Badges = [];
  if (graph.regleG5) {
    discardGround(graph.regleG5.grp);
    for (const el of graph.regleG5.els) el.remove();
    graph.regleG5 = null;
  }
  if (!d) return;
  const basic = (o: Record<string, unknown>) => new V.THREE.MeshBasicMaterial({ transparent: true, depthWrite: false, ...o });
  const neutral = <T extends SceneObject3D>(o: T): T => { o.raycast = () => {}; return o; };
  const k = P.clair ? 2.2 : 1;
  const c: IslandCtx = { V, scene, P, basic, neutral };
  if (showProjects) for (const island of islands) {
    const piece = pieceOf(island), was = kept.get(piece);
    if (was) { was.il = island; standing.push(was); continue; }
    drawIsland(c, island, tints, k);
    standing[standing.length - 1].piece = piece;
  }
  if (b2) drawPerimeter(b2, showTeams, showOrg);
  const extent = b2 ? Math.max(60, b2.myCircleR) : Math.max(60, ...islands.map((island) => Math.hypot(island.x, island.z) + island.R));
  drawFloor(c, extent);
  // City heights represent activity/size rather than context %, so omit the context ruler.
  if (!rendered().city) drawRule(c, d);
}
