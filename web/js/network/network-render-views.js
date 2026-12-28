
import { G5 } from './network-g5-pure.ts';
import { HALO_K, colorsHuman, openGuest, paletteScene } from './network-palette.js';
import { accountOf, toolOf } from './network-pure.js';
import { backgroundTexture, gleamTexture, burstTexture, crystalTexture, diskTexture, humanRingTexture, icon, ringTexture, stripTexture, textureFut, textureIcosa } from './network-textures.js';
import { drawCrown, drawHaloSlot, makeUnite } from './network-style.js';
import { editorialGoldMat, editorialSilverMat } from './network-metal.js';
import { graph } from './network-graph.ts';
import { mat, mix, sessionEnded } from './network-render-kit.js';
import { paintColumn } from './network-column.js';
import { sessionBands } from './network-bands.js';
import { tp } from '../i18n/i18n-pure.ts';

/**
 * @param {any} v @param {string} state
 */
function paintSprites(v, state) {
  const [icon, ring, plinth] = (v.extras || []).map((/** @type {any} */ e) => e.obj);
  const lintel = ((v.extras || []).find((/** @type {any} */ e) => e.obj.userData.band === 'lintel') || {}).obj;
  v.sph.material.opacity = 0;
  v.halo.visible = false;
  if (!icon) return;
  const working = !!v.travaille, job = !working && !!v.jobDeFond;
  if (v.dim) {
    icon.material.opacity = 0.08; ring.material.opacity = 0.04; plinth.material.opacity = 0.06;
    if (lintel) lintel.material.opacity = 0.06;
    return;
  }
  const off = state === 'injoignable', ended = sessionEnded(v);
  // Keep repo hue with a dotted ring for hibernated sessions instead of dead grey.
  const hib = state === 'hibernated';
  const painted = `${state}|${ended}|${working}|${job}|${hib}|${v.sph.userData.col}`;
  if (v.etatPeint !== painted) {
    v.etatPeint = painted;
    icon.material.color.set(off && !hib ? (ended ? paletteScene().sessionEteinte : paletteScene().repos) : v.sph.userData.col);
    const tex = ringTexture(working || (job || hib ? 'points' : false));
    if (ring.material.map !== tex) { ring.material.map = tex; ring.material.needsUpdate = true; }
    if (!working) ring.material.rotation = 0;
  }
  icon.material.opacity = hib ? 0.72 : ended ? 0.45 : off ? 0.85 : 1;
  ring.material.opacity = hib ? 0.55 : ended ? 0.22 : off ? 0.5 : working ? 1 : job ? 0.85 : 0.6;
  plinth.material.opacity = hib ? 0.75 : ended ? 0.45 : off ? 0.8 : 0.9;
  if (lintel) lintel.material.opacity = plinth.material.opacity;
}

/** @param {any} v @param {string} state @param {boolean} bare */
function paintSession(v, state, bare) {
  paintSprites(v, state);
  paintColumn(v, state, bare);
  const burst = v.extras && v.extras[4] && v.extras[4].obj;
  if (burst) burst.material.opacity = v.dim ? 0.08 : state === 'hibernated' ? 0.55
    : sessionEnded(v) ? 0.3 : state === 'injoignable' ? 0.8 : 0.95;
  if (v.colArmature) {
    const off = state === 'injoignable';
    const op = v.dim ? 0.08 : state === 'hibernated' ? 0.52 : sessionEnded(v) ? 0.32 : off ? 0.6 : v.travaille ? 0.96 : 0.78;
    v.colArmature.base.material.opacity = op;
    v.colArmature.cap.material.opacity = op;
  }
}

/** @param {any} v @param {string} state @param {boolean} bare */
function paintCity(v, state, bare) {
  paintSession(v, state, bare);
  if (v.colonne && !v.travaille && !v.dim) v.colonne.material.opacity = 0.05;
}

const BASE = {
  g5: true,
  /** @param {any} G @param {any} V */
  scene(G, V) {
    G.scene().background = backgroundTexture(V);
    G.scene().fog = null;
    return { bloom: null, decor: [] };
  },
  /** @param {any} v @param {string} type @param {number} t @param {number} dt */
  anime(v, type, t, dt) {
    if (type === 'agent') {
      const ring = v.extras && v.extras[1] && v.extras[1].obj;
      if (ring && v.travaille && !v.dim) ring.material.rotation -= dt * 0.0035;
    } else if (type === 'humain' && v.pbr && !v.dim) {
      v.ring.rotation.z += dt * 0.00035;
      const meridian = v.extras && v.extras[0] && v.extras[0].obj;
      if (meridian && meridian.isMesh) meridian.rotation.y -= dt * 0.00025;
    }
  },
  /** @param {any} n @param {number} r @param {string} col */
  agent(n, r, col) {
    const V = /** @type {any} */ (graph.V), geo = /** @type {any} */ (graph.geo);
    const s = n.sess || {};
    const grp = new V.THREE.Group();
    const sph = new V.THREE.Mesh(geo.sph, mat(V, { color: col, opacity: 0, depthWrite: false }));
    sph.userData.col = col;
    const halo = new V.THREE.Mesh(geo.sph, mat(V, { color: col, opacity: 0, depthWrite: false }));
    halo.visible = false;
    const sprite = (/** @type {any} */ tex, /** @type {any} */ color) => {
      const o = new V.THREE.Sprite(new V.THREE.SpriteMaterial({ map: tex, color: color, transparent: true,
        depthWrite: false }));
      o.raycast = () => {};
      return o;
    };
    const icosa = sprite(textureIcosa(), col);
    icosa.renderOrder = 3;
    const burst = sprite(burstTexture(toolOf(s.agent_type)), '#ffffff');
    burst.renderOrder = 4;
    const account = accountOf(s.agent_type, s.model || (s.metrics && s.metrics.model));
    const ring = sprite(ringTexture(false), paletteScene().comptes[account] || paletteScene().comptes.autre);
    ring.userData.compte = account;
    const [plinth, lintel] = sessionBands(s, s.agent_type, paletteScene(), stripTexture, sprite);
    sph.scale.setScalar(r);
    // Use unlit basic material because scene lights wash out shafts on light backgrounds.
    const column = new V.THREE.Mesh(geo.colonne, mat(V, { color: col, opacity: 0.55, map: textureFut(), depthWrite: false }));
    // Disable depthWrite on edges and armatures so they do not clip the plinth.
    const edges = new V.THREE.LineSegments(geo.colonneAretes, new V.THREE.LineBasicMaterial({ color: col,
      transparent: true, opacity: 0.6, depthWrite: false }));
    edges.raycast = () => {};
    const gleam = sprite(gleamTexture(), col);
    gleam.material.blending = mix(V);
    const P = paletteScene();
    const unit = makeUnite(V.THREE, G5.columnRadius, col, { fut: textureFut(), lueur: gleamTexture(),
      fente: stripTexture('fente', 64, 4, drawHaloSlot), couronne: icon('couronne', drawCrown) }, P.additif);
    let colArmature = null;
    if (P.editorial) {
      const colBase = new V.THREE.Mesh(geo.colCollar, editorialSilverMat(V, { opacity: 0.86, depthWrite: false }));
      const colCap = new V.THREE.Mesh(geo.colCap, editorialSilverMat(V, { opacity: 0.86, depthWrite: false }));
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
  /** @param {any} v @param {string} state */
  peindreSession(v, state) { paintSession(v, state, false); },
  /** @param {any} n @param {number} r */
  humain(n, r) {
    const V = /** @type {any} */ (graph.V), geo = /** @type {any} */ (graph.geo);
    const P = paletteScene();
    const Hc = colorsHuman(n);
    const grp = new V.THREE.Group();
    const sprite = (/** @type {any} */ tex, /** @type {any} */ color) => {
      const o = new V.THREE.Sprite(new V.THREE.SpriteMaterial({ map: tex, color: color, transparent: true,
        depthWrite: false }));
      o.raycast = () => {};
      return o;
    };
    if (P.editorial) {
      const closedGuest = !!(n.invite && !openGuest(n));
      const sph = new V.THREE.Mesh(geo.sphMetal, editorialGoldMat(V, { opacity: closedGuest ? 0.45 : 1, depthWrite: true }));
      const halo = new V.THREE.Mesh(geo.sph, mat(V, { color: Hc.de, opacity: 0, depthWrite: false }));
      halo.visible = false;
      const ring = new V.THREE.Mesh(geo.ringMetal, editorialGoldMat(V, { opacity: closedGuest ? 0.35 : 0.96, depthWrite: true }));
      ring.rotation.x = Math.PI / 2.6;
      ring.raycast = () => {};
      const meridian = new V.THREE.Mesh(geo.meridianMetal, editorialGoldMat(V, { opacity: closedGuest ? 0.25 : 0.85, depthWrite: true }));
      meridian.rotation.set(Math.PI / 5, Math.PI / 3, 0);
      meridian.raycast = () => {};
      const gleam = sprite(gleamTexture(), Hc.de);
      gleam.material.blending = mix(V);
      sph.scale.setScalar(r); ring.scale.setScalar(r); halo.scale.setScalar(r * HALO_K);
      grp.add(halo, gleam, sph, ring, meridian);
      return { grp, sph, ring, halo, pbr: true, extras: [{ obj: meridian, k: 1 }, { obj: gleam, k: 3.4 }] };
    }
    const sph = new V.THREE.Mesh(geo.sph, mat(V, { color: Hc.coeur, opacity: 0, depthWrite: false }));
    const halo = new V.THREE.Mesh(geo.sph, mat(V, { color: Hc.de, opacity: 0, depthWrite: false }));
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
    const V = /** @type {any} */ (graph.V), geo = /** @type {any} */ (graph.geo);
    const P = paletteScene();
    const grp = new V.THREE.Group();
    const faces = new V.THREE.Mesh(geo.octa, mat(V, { depthWrite: false }));
    faces.visible = false;
    const edges = new V.THREE.Sprite(new V.THREE.SpriteMaterial({ map: crystalTexture(), transparent: true,
      depthWrite: false }));
    const ringH = new V.THREE.Mesh(geo.anneauFil, P.editorial
      ? editorialGoldMat(V, { opacity: 0.92, depthWrite: true })
      : mat(V, {
        color: colorsHuman().coeur,
        opacity: 0.85,
        depthWrite: false,
      }));
    ringH.rotation.x = -Math.PI / 2;
    ringH.raycast = () => {};
    ringH.visible = false;
    const gleam = new V.THREE.Sprite(new V.THREE.SpriteMaterial({
      map: gleamTexture(), color: P.fil.actif, transparent: true, opacity: 0, depthWrite: false,
      blending: mix(V),
    }));
    gleam.raycast = () => {};
    gleam.visible = false;
    grp.add(gleam, faces, edges, ringH);
    return { grp, faces, edges, anneauH: ringH, gleam, extras: [{ obj: ringH, k: 0.8 }, { obj: gleam, k: 2.8 }] };
  },
  /** @param {any} v */
  peindreHumain(v) {
    if (v.pbr) {
      const closedGuest = !!(v.n.invite && !openGuest(v.n));
      v.sph.material.opacity = v.dim ? 0.14 : closedGuest ? 0.45 : 1;
      v.halo.visible = false;
      v.ring.material.opacity = v.dim ? 0.1 : closedGuest ? 0.35 : 0.96;
      const [meridian, gleam] = (v.extras || []).map((/** @type {any} */ e) => e.obj);
      if (meridian) meridian.material.opacity = v.dim ? 0.08 : closedGuest ? 0.25 : 0.85;
      if (gleam) gleam.material.opacity = v.dim ? 0.04 : v.n.invite ? (openGuest(v.n) ? 0.35 : 0.08) : 0.22;
      return;
    }
    v.sph.material.opacity = 0;
    v.halo.visible = false;
    // Keep human disc/ring opacity restrained so they do not overpower the scene.
    v.ring.material.opacity = v.dim ? 0.08 : 0.75;
    const [disk, gleam] = (v.extras || []).map((/** @type {any} */ e) => e.obj);
    if (disk) disk.material.opacity = v.dim ? 0.15 : 0.85;
    if (gleam) gleam.material.opacity = v.dim ? 0.05 : v.n.invite ? (openGuest(v.n) ? 0.65 : 0.1) : 0.4;
  },
};

export const CITY = {
  ...BASE,
  get nom() { return tp('net.rend_city'); },
  city: true,
  /** @param {any} v @param {string} state */
  peindreSession(v, state) { paintCity(v, state, false); },
};

export const CIRCUIT = {
  ...CITY,
  get nom() { return tp('net.rend_circuit'); },
  circuit: true,
  /** @param {any} v @param {string} state */
  peindreSession(v, state) { paintCity(v, state, true); },
  /** @param {any} G @param {any} V */
  scene(G, V) {
    return { ...BASE.scene(G, V), straight: true };
  },
};

export const PARTITION = {
  ...CITY,
  get nom() { return tp('partition.name'); },
  g5: false,
  partition: true,
};
