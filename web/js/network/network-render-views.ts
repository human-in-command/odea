
import { G5 } from './network-g5-pure.ts';
import { HALO_K, colorsHuman, openGuest, paletteScene } from './network-palette.ts';
import { accountOf, toolOf } from './network-pure.ts';
import { backgroundTexture, gleamTexture, burstTexture, crystalTexture, diskTexture, humanRingTexture, icon, ringTexture, stripTexture, textureFut, textureIcosa } from './network-textures.ts';
import { drawCrown, drawHaloSlot, makeUnite } from './network-style.ts';
import { editorialGoldMat, editorialSilverMat } from './network-metal.ts';
import { graph } from './network-graph.ts';
import { mat, mix, sessionEnded } from './network-render-kit.ts';
import { paintColumn } from './network-column.ts';
import { sessionBands } from './network-bands.ts';
import { tp } from '../i18n/i18n-pure.ts';

interface RenderObj {
  isMesh?: boolean;
  visible: boolean;
  raycast: () => void;
  renderOrder: number;
  rotation: { x: number; y: number; z: number; set(x: number, y: number, z: number): void };
  scale: { setScalar(s: number): void };
  userData: Record<string, unknown>;
  material: {
    opacity: number;
    color: { set(c: string): void };
    map: unknown;
    needsUpdate: boolean;
    rotation: number;
    blending?: unknown;
  };
}

interface RenderVisual {
  n: { invite?: boolean; humain?: { active?: boolean } };
  dim?: boolean;
  travaille?: boolean;
  jobDeFond?: boolean;
  etatPeint?: string | null;
  pbr?: boolean;
  sph: RenderObj;
  halo: RenderObj;
  ring: RenderObj;
  colonne?: RenderObj;
  colArmature?: { base: RenderObj; cap: RenderObj } | null;
  extras?: Array<{ obj: RenderObj; k: number }>;
}

interface RenderThree {
  Group: new () => { add(...args: unknown[]): void };
  Mesh: new (g: unknown, m: unknown) => RenderObj;
  Sprite: new (m: unknown) => RenderObj;
  SpriteMaterial: new (o: Record<string, unknown>) => unknown;
  LineSegments: new (g: unknown, m: unknown) => RenderObj;
  LineBasicMaterial: new (o: Record<string, unknown>) => unknown;
}

interface RenderVendor {
  THREE: RenderThree;
}

function paintSprites(v: RenderVisual, state: string) {
  const [icon, ring, plinth] = (v.extras || []).map((e) => e.obj);
  const lintel = ((v.extras || []).find((e) => e.obj.userData.band === 'lintel') || {} as { obj?: RenderObj }).obj;
  v.sph.material.opacity = 0;
  v.halo.visible = false;
  if (!icon) return;
  const working = !!v.travaille, job = !working && !!v.jobDeFond;
  if (v.dim) {
    icon.material.opacity = 0.08; ring.material.opacity = 0.04; plinth.material.opacity = 0.06;
    if (lintel) lintel.material.opacity = 0.06;
    return;
  }
  const off = state === 'injoignable', ended = sessionEnded(v as unknown as Parameters<typeof sessionEnded>[0]);
  // Keep repo hue with a dotted ring for hibernated sessions instead of dead grey.
  const hib = state === 'hibernated';
  const painted = `${state}|${ended}|${working}|${job}|${hib}|${v.sph.userData.col}`;
  if (v.etatPeint !== painted) {
    v.etatPeint = painted;
    icon.material.color.set(off && !hib ? (ended ? paletteScene().sessionEteinte : paletteScene().repos) : (v.sph.userData.col as string));
    const tex = ringTexture(working || (job || hib ? 'points' : false));
    if (ring.material.map !== tex) { ring.material.map = tex; ring.material.needsUpdate = true; }
    if (!working) ring.material.rotation = 0;
  }
  icon.material.opacity = hib ? 0.72 : ended ? 0.45 : off ? 0.85 : 1;
  ring.material.opacity = hib ? 0.55 : ended ? 0.22 : off ? 0.5 : working ? 1 : job ? 0.85 : 0.6;
  plinth.material.opacity = hib ? 0.75 : ended ? 0.45 : off ? 0.8 : 0.9;
  if (lintel) lintel.material.opacity = plinth.material.opacity;
}

function paintSession(v: RenderVisual, state: string, bare: boolean) {
  paintSprites(v, state);
  paintColumn(v as unknown as Parameters<typeof paintColumn>[0], state, bare);
  const burst = v.extras && v.extras[4] && v.extras[4].obj;
  if (burst) burst.material.opacity = v.dim ? 0.08 : state === 'hibernated' ? 0.55
    : sessionEnded(v as unknown as Parameters<typeof sessionEnded>[0]) ? 0.3 : state === 'injoignable' ? 0.8 : 0.95;
  if (v.colArmature) {
    const off = state === 'injoignable';
    const op = v.dim ? 0.08 : state === 'hibernated' ? 0.52 : sessionEnded(v as unknown as Parameters<typeof sessionEnded>[0]) ? 0.32 : off ? 0.6 : v.travaille ? 0.96 : 0.78;
    v.colArmature.base.material.opacity = op;
    v.colArmature.cap.material.opacity = op;
  }
}

function paintCity(v: RenderVisual, state: string, bare: boolean) {
  paintSession(v, state, bare);
  if (v.colonne && !v.travaille && !v.dim) v.colonne.material.opacity = 0.05;
}

const BASE = {
  g5: true,
  scene(G: { scene(): { background: unknown; fog: unknown } }, V: RenderVendor) {
    G.scene().background = backgroundTexture(V as unknown as Parameters<typeof backgroundTexture>[0]);
    G.scene().fog = null;
    return { bloom: null, decor: [] as unknown[] };
  },
  anime(v: RenderVisual, type: string, t: number, dt: number) {
    if (type === 'agent') {
      const ring = v.extras && v.extras[1] && v.extras[1].obj;
      if (ring && v.travaille && !v.dim) ring.material.rotation -= dt * 0.0035;
    } else if (type === 'humain' && v.pbr && !v.dim) {
      v.ring.rotation.z += dt * 0.00035;
      const meridian = v.extras && v.extras[0] && v.extras[0].obj;
      if (meridian && meridian.isMesh) meridian.rotation.y -= dt * 0.00025;
    }
  },
  agent(n: { sess?: { agent_type?: string; model?: string; metrics?: { model?: string } } }, r: number, col: string) {
    const V = graph.V as unknown as RenderVendor, geo = graph.geo as Record<string, unknown>;
    const s = n.sess || {};
    const grp = new V.THREE.Group();
    const sph = new V.THREE.Mesh(geo.sph, mat(V as unknown as Parameters<typeof mat>[0], { color: col, opacity: 0, depthWrite: false }));
    sph.userData.col = col;
    const halo = new V.THREE.Mesh(geo.sph, mat(V as unknown as Parameters<typeof mat>[0], { color: col, opacity: 0, depthWrite: false }));
    halo.visible = false;
    const sprite = (tex: unknown, color: string) => {
      const o = new V.THREE.Sprite(new V.THREE.SpriteMaterial({ map: tex, color: color, transparent: true,
        depthWrite: false }));
      o.raycast = () => {};
      return o;
    };
    const icosa = sprite(textureIcosa(), col);
    icosa.renderOrder = 3;
    const burst = sprite(burstTexture(toolOf(s.agent_type!)), '#ffffff');
    burst.renderOrder = 4;
    const account = accountOf(s.agent_type!, (s.model || (s.metrics && s.metrics.model))!);
    const ring = sprite(ringTexture(false), paletteScene().comptes![account] || paletteScene().comptes!.autre);
    ring.userData.compte = account;
    const [plinth, lintel] = sessionBands(s as unknown as Parameters<typeof sessionBands>[0], s.agent_type!, paletteScene(), stripTexture, sprite as unknown as Parameters<typeof sessionBands>[4]);
    sph.scale.setScalar(r);
    // Use unlit basic material because scene lights wash out shafts on light backgrounds.
    const column = new V.THREE.Mesh(geo.colonne, mat(V as unknown as Parameters<typeof mat>[0], { color: col, opacity: 0.55, map: textureFut(), depthWrite: false }));
    // Disable depthWrite on edges and armatures so they do not clip the plinth.
    const edges = new V.THREE.LineSegments(geo.colonneAretes, new V.THREE.LineBasicMaterial({ color: col,
      transparent: true, opacity: 0.6, depthWrite: false }));
    edges.raycast = () => {};
    const gleam = sprite(gleamTexture(), col);
    gleam.material.blending = mix(V as unknown as Parameters<typeof mix>[0]);
    const P = paletteScene();
    const unit = makeUnite(V.THREE as unknown as Parameters<typeof makeUnite>[0], G5.columnRadius, col, { fut: textureFut(), lueur: gleamTexture(),
      fente: stripTexture('fente', 64, 4, drawHaloSlot), couronne: icon('couronne', drawCrown) }, P.additif);
    let colArmature = null;
    if (P.editorial) {
      const colBase = new V.THREE.Mesh(geo.colCollar, editorialSilverMat(V as unknown as Parameters<typeof editorialSilverMat>[0], { opacity: 0.86, depthWrite: false }));
      const colCap = new V.THREE.Mesh(geo.colCap, editorialSilverMat(V as unknown as Parameters<typeof editorialSilverMat>[0], { opacity: 0.86, depthWrite: false }));
      colBase.raycast = () => {};
      colCap.raycast = () => {};
      colArmature = { base: colBase, cap: colCap };
      grp.add(colBase, colCap);
    }
    grp.add(column, edges, ...(unit ? unit.objets : []), halo, sph, gleam, ring, icosa, burst, plinth,
      ...(lintel ? [lintel] : []));
    return { grp, sph, halo, colonne: column, aretes: edges, unite: unit, colArmature, extras: [{ obj: icosa, k: 2.5 }, { obj: ring, k: 3.2 },
      { obj: plinth, k: 1.05 }, { obj: gleam, k: 6.5 }, { obj: burst, k: 2.5 },
      ...(lintel ? [{ obj: lintel, k: 1.15 }] : [])] };
  },
  peindreSession(v: RenderVisual, state: string) { paintSession(v, state, false); },
  humain(n: { invite?: boolean; humain?: { active?: boolean } }, r: number) {
    const V = graph.V as unknown as RenderVendor, geo = graph.geo as Record<string, unknown>;
    const P = paletteScene();
    const Hc = colorsHuman(n as unknown as Parameters<typeof colorsHuman>[0]);
    const grp = new V.THREE.Group();
    const sprite = (tex: unknown, color: string) => {
      const o = new V.THREE.Sprite(new V.THREE.SpriteMaterial({ map: tex, color: color, transparent: true,
        depthWrite: false }));
      o.raycast = () => {};
      return o;
    };
    if (P.editorial) {
      const closedGuest = !!(n.invite && !openGuest(n as unknown as Parameters<typeof openGuest>[0]));
      const sph = new V.THREE.Mesh(geo.sphMetal, editorialGoldMat(V as unknown as Parameters<typeof editorialGoldMat>[0], { opacity: closedGuest ? 0.45 : 1, depthWrite: true }));
      const halo = new V.THREE.Mesh(geo.sph, mat(V as unknown as Parameters<typeof mat>[0], { color: Hc.de, opacity: 0, depthWrite: false }));
      halo.visible = false;
      const ring = new V.THREE.Mesh(geo.ringMetal, editorialGoldMat(V as unknown as Parameters<typeof editorialGoldMat>[0], { opacity: closedGuest ? 0.35 : 0.96, depthWrite: true }));
      ring.rotation.x = Math.PI / 2.6;
      ring.raycast = () => {};
      const meridian = new V.THREE.Mesh(geo.meridianMetal, editorialGoldMat(V as unknown as Parameters<typeof editorialGoldMat>[0], { opacity: closedGuest ? 0.25 : 0.85, depthWrite: true }));
      meridian.rotation.set(Math.PI / 5, Math.PI / 3, 0);
      meridian.raycast = () => {};
      const gleam = sprite(gleamTexture(), Hc.de);
      gleam.material.blending = mix(V as unknown as Parameters<typeof mix>[0]);
      sph.scale.setScalar(r); ring.scale.setScalar(r); halo.scale.setScalar(r * HALO_K);
      grp.add(halo, gleam, sph, ring, meridian);
      return { grp, sph, ring, halo, pbr: true, extras: [{ obj: meridian, k: 1 }, { obj: gleam, k: 3.4 }] };
    }
    const sph = new V.THREE.Mesh(geo.sph, mat(V as unknown as Parameters<typeof mat>[0], { color: Hc.coeur, opacity: 0, depthWrite: false }));
    const halo = new V.THREE.Mesh(geo.sph, mat(V as unknown as Parameters<typeof mat>[0], { color: Hc.de, opacity: 0, depthWrite: false }));
    halo.visible = false;
    const disk = sprite(diskTexture(), n.invite ? Hc.de : P.electron.tete);
    const gleam = sprite(gleamTexture(), Hc.de);
    const ring = sprite(humanRingTexture(), n.invite ? Hc.a : P.vif);
    const depthMask = new V.THREE.Sprite(new V.THREE.SpriteMaterial({
      map: diskTexture(), transparent: true, colorWrite: false, depthWrite: true, alphaTest: 0.5,
    }));
    depthMask.raycast = () => {};
    depthMask.renderOrder = 0.5;
    sph.scale.setScalar(r); ring.scale.setScalar(r); halo.scale.setScalar(r * HALO_K);
    grp.add(halo, gleam, sph, ring, disk, depthMask);
    return { grp, sph, ring, halo, extras: [{ obj: disk, k: 1.5 }, { obj: gleam, k: 4.2 }, { obj: depthMask, k: 1.5 }] };
  },
  fil() {
    const V = graph.V as unknown as RenderVendor, geo = graph.geo as Record<string, unknown>;
    const P = paletteScene();
    const grp = new V.THREE.Group();
    const faces = new V.THREE.Mesh(geo.octa, mat(V as unknown as Parameters<typeof mat>[0], { depthWrite: false }));
    faces.visible = false;
    const edges = new V.THREE.Sprite(new V.THREE.SpriteMaterial({ map: crystalTexture(), transparent: true,
      depthWrite: false }));
    const ringH = new V.THREE.Mesh(geo.anneauFil, P.editorial
      ? editorialGoldMat(V as unknown as Parameters<typeof editorialGoldMat>[0], { opacity: 0.92, depthWrite: true })
      : mat(V as unknown as Parameters<typeof mat>[0], {
        color: colorsHuman().coeur,
        opacity: 0.85,
        depthWrite: false,
      }));
    ringH.rotation.x = -Math.PI / 2;
    ringH.raycast = () => {};
    ringH.visible = false;
    const gleam = new V.THREE.Sprite(new V.THREE.SpriteMaterial({
      map: gleamTexture(), color: P.fil.actif, transparent: true, opacity: 0, depthWrite: false,
      blending: mix(V as unknown as Parameters<typeof mix>[0]),
    }));
    gleam.raycast = () => {};
    gleam.visible = false;
    grp.add(gleam, faces, edges, ringH);
    return { grp, faces, edges, anneauH: ringH, gleam, extras: [{ obj: ringH, k: 0.8 }, { obj: gleam, k: 2.8 }] };
  },
  peindreHumain(v: RenderVisual) {
    if (v.pbr) {
      const closedGuest = !!(v.n.invite && !openGuest(v.n as unknown as Parameters<typeof openGuest>[0]));
      v.sph.material.opacity = v.dim ? 0.14 : closedGuest ? 0.45 : 1;
      v.halo.visible = false;
      v.ring.material.opacity = v.dim ? 0.1 : closedGuest ? 0.35 : 0.96;
      const [meridian, gleam] = (v.extras || []).map((e) => e.obj);
      if (meridian) meridian.material.opacity = v.dim ? 0.08 : closedGuest ? 0.25 : 0.85;
      if (gleam) gleam.material.opacity = v.dim ? 0.04 : v.n.invite ? (openGuest(v.n as unknown as Parameters<typeof openGuest>[0]) ? 0.35 : 0.08) : 0.22;
      return;
    }
    v.sph.material.opacity = 0;
    v.halo.visible = false;
    // Keep human disc/ring opacity restrained so they do not overpower the scene.
    v.ring.material.opacity = v.dim ? 0.08 : 0.75;
    const [disk, gleam] = (v.extras || []).map((e) => e.obj);
    if (disk) disk.material.opacity = v.dim ? 0.15 : 0.85;
    if (gleam) gleam.material.opacity = v.dim ? 0.05 : v.n.invite ? (openGuest(v.n as unknown as Parameters<typeof openGuest>[0]) ? 0.65 : 0.1) : 0.4;
  },
};

export const CITY = {
  ...BASE,
  get nom() { return tp('net.rend_city'); },
  city: true,
  peindreSession(v: RenderVisual, state: string) { paintCity(v, state, false); },
};

export const CIRCUIT = {
  ...CITY,
  get nom() { return tp('net.rend_circuit'); },
  circuit: true,
  peindreSession(v: RenderVisual, state: string) { paintCity(v, state, true); },
  scene(G: { scene(): { background: unknown; fog: unknown } }, V: RenderVendor) {
    return { ...BASE.scene(G, V), straight: true };
  },
};

export const PARTITION = {
  ...CITY,
  get nom() { return tp('partition.name'); },
  g5: false,
  partition: true,
};
