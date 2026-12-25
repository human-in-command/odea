/*
 * Odea v2 — the user's interface, network-render-views.js:
 * the two renderings of the Network scene, a table of drawing functions over `graph`. The City:
 * sessions placed around who launched them, columns as tall as the work of the last hour and as
 * wide as their rank, filled and lit at work, outlined at rest; the humans as discs or metal
 * spheres, threads as crystals. The Forest of time keeps the same places. Stateless.
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { CIRCUIT_HUMAN } from './network-circuit-tracks-pure.js';
import { G5 } from './network-g5-pure.js';
import { HALO_K, colorsHuman, openGuest, paletteScene } from './network-palette.js';
import { accountOf, toolOf } from './network-pure.js';
import { backgroundTexture, gleamTexture, burstTexture, crystalTexture, diskTexture, humanRingTexture, icon, ringTexture, stripTexture, textureFut, textureIcosa } from './network-textures.js';
import { drawCrown, drawHaloSlot, makeUnite } from './network-style.js';
import { editorialGoldMat, editorialSilverMat } from './network-metal.js';
import { graph } from './network-graph.js';
import { mat, mix, sessionEnded } from './network-render-kit.js';
import { paintColumn } from './network-column.js';
import { sessionBands } from './network-bands.js';
import { tp } from '../i18n/i18n-pure.js';

/**
 * The logo, ring and plinth of a session according to its state.
 * @param {any} v the objects of a session @param {string} state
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
  const hib = state === 'hibernated';   // repo hue stays, calm dotted ring, never dead grey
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

/** @param {any} v @param {string} state @param {boolean} bare no light at the head */
function paintSession(v, state, bare) {
  paintSprites(v, state);
  paintColumn(v, state, bare);
  // the sparkle (sign and reflections) follows the head state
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
  // at rest the shaft leaves only its outline
  if (v.colonne && !v.travaille && !v.dim) v.colonne.material.opacity = 0.05;
}

// What both renderings draw: a session is a column, a thread a diamond, the user a disc or a
// metal sphere at the center. `g5`: the places are computed by the layout, not simulated.
const BASE = {
  // the G5 layout (`network-g5-pure.layoutG5`): islands in rows, columns = context, threads
  // upstairs; places are computed, not simulated.
  g5: true,
  /** @param {any} G @param {any} V */
  scene(G, V) {
    G.scene().background = backgroundTexture(V);
    G.scene().fog = null;
    return { bloom: null, decor: [] };
  },
  // the account arc spins while the session works; in Editorial, metallic human
  // rings drift slowly so specular highlights shimmer across the gold.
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
    // the session tops its column: a hexagonal shaft in the repository color, from ground to
    // head (height = context, repositioned at each frame by `setColumn`); a glow when
    // working. The shaft is hovered like it.
    // (flat color: library lights whitened the shaft on pearl)
    const column = new V.THREE.Mesh(geo.colonne, mat(V, { color: col, opacity: 0.55, map: textureFut(), depthWrite: false }));
    const edges = new V.THREE.LineSegments(geo.colonneAretes, new V.THREE.LineBasicMaterial({ color: col,
      transparent: true, opacity: 0.6, depthWrite: false }));   // they must not cut the plinth
    edges.raycast = () => {};
    const gleam = sprite(gleamTexture(), col);
    gleam.material.blending = mix(V);
    // the unit of the active 3D style (split G, leaves I, cage J)
    const P = paletteScene();
    const unit = makeUnite(V.THREE, G5.columnRadius, col, { fut: textureFut(), lueur: gleamTexture(),
      fente: stripTexture('fente', 64, 4, drawHaloSlot), couronne: icon('couronne', drawCrown) }, P.additif);
    // In Editorial, add brushed silver structural collar and capital rings to the column
    // while keeping the shaft and head vivid in the repository color.
    let colArmature = null;
    if (P.editorial) {
      // no depth write: like the column edges, the silver capital must not cut the plinth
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
      // Editorial PBR: sculptural metallic gold sphere, halo torus, and meridian trim ring.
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
    // the gateway guest, all amber (disc, glow, ring); other palettes keep their light disc
    // and white ring.
    const disk = sprite(diskTexture(), n.invite ? Hc.de : P.electron.tete);
    const gleam = sprite(gleamTexture(), Hc.de);
    const ring = sprite(humanRingTexture(), n.invite ? Hc.a : P.vif);
    sph.scale.setScalar(r); ring.scale.setScalar(r); halo.scale.setScalar(r * HALO_K);
    grp.add(halo, gleam, sph, ring, disk);
    return { grp, sph, ring, halo, extras: [{ obj: disk, k: 1.5 }, { obj: gleam, k: 4.2 }] };
  },
  fil() {
    const V = /** @type {any} */ (graph.V), geo = /** @type {any} */ (graph.geo);
    const P = paletteScene();
    const grp = new V.THREE.Group();
    const faces = new V.THREE.Mesh(geo.octa, mat(V, { depthWrite: false }));
    faces.visible = false;
    // the diamond is a sprite: `dressThread` sets color and opacity like on crystal edges
    const edges = new V.THREE.Sprite(new V.THREE.SpriteMaterial({ map: crystalTexture(), transparent: true,
      depthWrite: false }));
    // a light flat ring around a thread the human writes in (`dressThread` shows or hides
    // it). In Editorial, rendered in metallic gold.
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
    // disc, ring and glow of humans and guests lowered a notch: their dots remained the
    // brightest of the scene.
    v.ring.material.opacity = v.dim ? 0.08 : 0.75;
    const [disk, gleam] = (v.extras || []).map((/** @type {any} */ e) => e.obj);
    if (disk) disk.material.opacity = v.dim ? 0.15 : 0.85;
    // the glow of a guest, stronger (it must jump out)
    if (gleam) gleam.material.opacity = v.dim ? 0.05 : v.n.invite ? (openGuest(v.n) ? 0.65 : 0.1) : 0.4;
  },
};

export const CITY = {
  ...BASE,
  get nom() { return tp('net.rend_city'); },
  city: true,
  /** @param {any} v the objects of a session @param {string} state */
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
  /** @param {any} n @param {number} r */
  humain(n, r) {
    if (n.invite || n.teammate) return CITY.humain(n, r);
    const V = /** @type {any} */ (graph.V), geo = /** @type {any} */ (graph.geo), grp = new V.THREE.Group();
    const unseen = () => new V.THREE.Mesh(geo.sph, new V.THREE.MeshBasicMaterial({ visible: false }));
    const sph = unseen(), ring = unseen(), halo = unseen(), P = paletteScene();
    const globe = CIRCUIT_HUMAN - 2, shown = P.editorial
      ? new V.THREE.Mesh(geo.ringMetal, editorialGoldMat(V, { opacity: 0.96, depthWrite: true }))
      : new V.THREE.Sprite(new V.THREE.SpriteMaterial({ map: humanRingTexture(), color: P.vif, transparent: true, depthWrite: false }));
    if (P.editorial) { shown.rotation.x = Math.PI / 2.6; shown.scale.setScalar(globe / 0.85); }
    else shown.scale.setScalar(2 * globe * 1.48 / 0.85);
    shown.raycast = () => {};
    halo.visible = false;
    grp.add(sph, ring, halo, circuitGlobe(V), shown);
    return { grp, sph, ring, halo, extras: [] };
  },
};

/** @param {any} V */
function circuitGlobe(V) {
  const color = getComputedStyle(document.documentElement).getPropertyValue('--view-human-globe').trim();
  const globe = new V.THREE.Mesh(new V.THREE.SphereGeometry(CIRCUIT_HUMAN - 2, 48, 32), new V.THREE.ShaderMaterial({
    uniforms: { uC: { value: new V.THREE.Color(color) } },
    vertexShader: `varying vec3 vN,vV; void main(){ vec4 p=modelMatrix*vec4(position,1.0); vN=normalize(mat3(modelMatrix)*normal);
      vV=cameraPosition-p.xyz; gl_Position=projectionMatrix*viewMatrix*p; }`,
    fragmentShader: `uniform vec3 uC; varying vec3 vN,vV; void main(){ vec3 n=normalize(vN), v=normalize(vV);
      float d=max(0.0,dot(n,normalize(vec3(-0.5,0.7,0.5)))), s=pow(max(0.0,dot(reflect(-v,n),normalize(vec3(-0.5,0.8,0.5)))),24.0);
      gl_FragColor=vec4(uC*(0.45+0.65*d)+vec3(s*0.6),1.0);
      #include <colorspace_fragment>
    }`,
  }));
  globe.raycast = () => {};
  return globe;
}

/** The forest of time: the city's places, each column a stem whose height is time. */
export const FOREST = {
  ...CITY,
  get nom() { return tp('net.rend_forest'); },
  forest: true,
};
