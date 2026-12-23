/*
 * Odea v2 — the user's interface, network-envelopes.js:
 * the envelopes of the Network view: a ring around each team and around the organization, and
 * the names drawn on them. Owner of the envelope objects (`graph.depots`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { $, appendAll, clear, h } from '../core/core.js';
import { activeLayers } from './network-links.js';
import { currentZone } from './network-zone.js';
import { editorialSilverMat } from './network-metal.js';
import { graph } from './network-graph.js';
import { radiusOf } from './network-sizes.js';
import { nodeVisibleUnderLayers, organizationSummary, teamGroups } from '../threads/share-pure.js';
import { paletteScene } from './network-palette.js';
import { tn, tp } from '../i18n/i18n-pure.js';

// -- team rings -----------------------------------------------
//
// An "Organization › Team" ring surrounds the
// liaison session and the open shared threads of the team (`share-pure.teamGroups`).
// Color of the interface accent, outside the repository palette: a team ring does not blend
// with a repository; thin double line where the repository has only one. Without an
// availability, no ring: the user's scene does not change.
const COLOR_TEAM = () => paletteScene().equipe;
const RING_REPO = 0.4;       // outline opacity (no fill, to remain an outline)
const ENVELOPE = { suivi: 110, fondu: 500 };   // ms: tracking of the displayed circle, fade of a
                                                // new circle
const MARGIN_TEAM = 18;
const MARGIN_ORG = 42;

/** @typedef {import('./network-style-3d.js').Lib3d} Lib3d */

/**
 * A node as the envelopes measure it: a placed node (`network-sizes.SizedNode`) whose
 * coordinates are set (`teamEnvelope` and `orgEnvelope` only ever see nodes the layout has
 * placed).
 * @typedef {import('./network-sizes.js').SizedNode & {x: number, y: number, z: number}} PlacedNode
 */

/** The circle of an envelope: its center and its radius. */
/** @typedef {{cx: number, cy: number, cz: number, r: number}} EnvelopeCircle */

/**
 * One envelope of the frame, as `envelopes` returns it.
 * @typedef {object} EnvelopeOut
 * @property {string} cle its key (`e:<team id>`, `org:active`)
 * @property {EnvelopeCircle} e
 * @property {string} col
 * @property {string} nom
 * @property {string|null} [sub]
 * @property {boolean} equipe a team ring
 * @property {boolean} [organisation] the organization halo
 */

/**
 * One envelope on screen: `grp` its three.js group (turned toward the camera), `rings` its
 * dashed circle and, in Editorial, its brushed metal ring, `el` its HTML name; `e` the
 * displayed circle, which follows its target; `t` the last frame it moved, `ne` its birth,
 * `fondu` its fade. `el.__w` and `el.__h` are left for the framing (network-frame.js).
 * @typedef {object} EnvelopeView
 * @property {Lib3d} grp
 * @property {Lib3d[]} rings
 * @property {HTMLElement & {__w?: number, __h?: number}} el
 * @property {string|null} col
 * @property {string|null} nom
 * @property {string|null} sub
 * @property {EnvelopeCircle} e
 * @property {number} t
 * @property {number} ne
 * @property {number} [fondu]
 */

/**
 * A name placed on screen: its envelope, its place and its size, for the layout that keeps
 * the names from overlapping.
 * @typedef {object} NamePos
 * @property {EnvelopeView} v
 * @property {number} x @property {number} y @property {number} w @property {number} h
 */

/**
 * `graph` as this module reads it: the drawing fields of `SceneGraph`, plus the envelopes it
 * owns (`depots`, set below), the last read overview (`dernierOv`, network-update-read.js)
 * and the G5 layout record (`g5`, network-g5.js) — `g5.b2` says the shared model is drawn on
 * the ground plane.
 * @typedef {import('./network-style-3d.js').SceneGraph & {
 *   depots?: Map<string, EnvelopeView>,
 *   dernierOv?: import('../threads/share-pure.js').SharingOverview|null,
 *   g5?: import('./network-facts.js').SceneGraph['g5'],
 * }} EnvelopeGraph
 */
const view = /** @type {EnvelopeGraph} */ (/** @type {unknown} */ (graph));   // see `SceneGraph`

/** Bounding sphere of the active organization around all placed nodes.
 * @param {Iterable<PlacedNode>} nodes
 * @returns {EnvelopeCircle|null}
 */
function orgEnvelope(nodes) {
  let x0 = Infinity, y0 = Infinity, z0 = Infinity, x1 = -Infinity, y1 = -Infinity, z1 = -Infinity;
  let count = 0;
  for (const n of nodes) {
    if (!Number.isFinite(n.x) || !Number.isFinite(n.y) || !Number.isFinite(n.z)) continue;
    const r = radiusOf(n);
    x0 = Math.min(x0, n.x - r); x1 = Math.max(x1, n.x + r);
    y0 = Math.min(y0, n.y - r); y1 = Math.max(y1, n.y + r);
    z0 = Math.min(z0, n.z - r); z1 = Math.max(z1, n.z + r);
    count += 1;
  }
  if (!count) return null;
  const cx = (x0 + x1) / 2, cy = (y0 + y1) / 2, cz = (z0 + z1) / 2;
  let r = 0;
  for (const n of nodes) {
    if (!Number.isFinite(n.x) || !Number.isFinite(n.y) || !Number.isFinite(n.z)) continue;
    r = Math.max(r, Math.hypot(n.x - cx, n.y - cy, n.z - cz) + radiusOf(n));
  }
  return { cx, cy, cz, r: r + MARGIN_ORG };
}

/**
 * Bounding sphere of a team, threads included.
 * @param {import('../threads/share-pure.js').TeamGroup<PlacedNode>} g
 * @returns {EnvelopeCircle}
 */
function teamEnvelope(g) {
  const d = g.nodes.map(n => Math.hypot(n.x - g.cx, n.y - g.cy, n.z - g.cz) + radiusOf(n)).sort((a, b) => a - b);
  const q3 = d[Math.min(d.length - 1, Math.floor(d.length * 0.75))];
  return { cx: g.cx, cy: g.cy, cz: g.cz, r: Math.min(d[d.length - 1], q3 * 1.5) + MARGIN_TEAM };
}

/** The envelopes of the frame: teams, and organization halo.
 * @returns {EnvelopeOut[]}
 */
export function envelopes() {
  // In G5 sharing mode, team quarters, satellite circles, and the outer organization ring
  // are drawn cleanly on the ground plane inside `updateIslands` instead of billboard rings.
  if (view.g5 && view.g5.b2) return [];
  /** @type {EnvelopeOut[]} */
  const out = [];
  const layers = activeLayers(view.dernierOv);
  if (layers && nodeVisibleUnderLayers({ type: 'team' }, layers)) {
    for (const [id, g] of teamGroups(graph.nodes.values())) {
      out.push({ cle: `e:${id}`, e: teamEnvelope(g), col: COLOR_TEAM(), nom: g.label, equipe: true });
    }
  }
  if (layers && nodeVisibleUnderLayers({ type: 'organization' }, layers)) {
    const org = organizationSummary(view.dernierOv);
    const e = org ? orgEnvelope(graph.nodes.values()) : null;
    if (org && e) {
      out.push({
        cle: 'org:active',
        e,
        col: paletteScene().fil.actif,
        nom: tp('net.org_halo_title', { name: org.name }),
        sub: tp('net.org_halo_sub', {
          members: tn('net.n_people', org.memberCount),
          teams: tn('net.n_teams', org.teamCount),
        }),
        equipe: false,
        organisation: true,
      });
    }
  }
  return out;
}

/**
 * Places, moves and removes the envelopes (called at each frame, before labels). An envelope
 * = a ring turned toward the camera (the outline reads without overloading), double for a
 * team; its name lives in HTML, at the top.
 * @param {Lib3d} cam the camera (a library object, `Lib3d`)
 * @param {Lib3d} camDir the direction the camera looks at
 * @param {number} hPx half the height of the scene, in px
 * @param {number} wL the width of the scene, in px
 */
export function updateEnvelopes(cam, camDir, hPx, wL) {
  const V = view.V, scene = view.G.scene();
  if (!view.depots) view.depots = new Map();
  const list = envelopes();
  const views = new Set(list.map(x => x.cle));
  for (const [key, v] of view.depots) {
    if (views.has(key)) continue;
    scene.remove(v.grp); v.rings.forEach((/** @type {Lib3d} */ r) => r.material.dispose()); v.el.remove();
    view.depots.delete(key);
  }
  const top = new V.THREE.Vector3();
  /** @type {NamePos[]} */
  const names = [];
  const tNow = performance.now();
  for (const x of list) {
    /** @type {EnvelopeView|undefined} */
    let v = view.depots.get(x.cle);
    if (!v) {
      const grp = new V.THREE.Group();
      // a single dotted circle (a team no longer doubles it, no inner band of light).
      const rings = [1].map((r) => {
        const pts = [];
        for (let i = 0; i < 160; i++) {
          const a = (i / 160) * Math.PI * 2;
          pts.push(new V.THREE.Vector3(Math.cos(a) * r, Math.sin(a) * r, 0));
        }
        const ring = new V.THREE.LineLoop(new V.THREE.BufferGeometry().setFromPoints(pts),
          new V.THREE.LineDashedMaterial({ transparent: true,
            opacity: x.organisation ? RING_REPO * 1.15 : RING_REPO * 1.6,
            depthWrite: false,
            dashSize: x.organisation ? 0.02 : 0.035,
            gapSize: x.organisation ? 0.022 : 0.028 }));
        ring.computeLineDistances();
        ring.material.userData.op0 = ring.material.opacity;
        ring.raycast = () => {}; ring.renderOrder = x.organisation ? -2 : -1;  // neither hover nor grab
        grp.add(ring);
        return ring;
      });
      // In Editorial, add a brushed silver metallic orbital ring to organization and team envelopes.
      if (paletteScene().editorial && (x.organisation || x.equipe)) {
        const metalRing = new V.THREE.Mesh(
          new V.THREE.TorusGeometry(1, x.organisation ? 0.008 : 0.006, 10, 128),
          editorialSilverMat(V, { opacity: x.organisation ? 0.58 : 0.68, depthWrite: false }),
        );
        metalRing.userData.pbrMetal = true;
        metalRing.material.userData.op0 = metalRing.material.opacity;
        metalRing.raycast = () => {};
        metalRing.renderOrder = x.organisation ? -2 : -1;
        grp.add(metalRing);
        rings.push(metalRing);
      }
      scene.add(grp);
      const cls = x.organisation ? 'glabel depot organisation' : x.equipe ? 'glabel depot equipe' : 'glabel depot';
      const el = h('span', { class: cls });
      if (view.labelLayer) view.labelLayer.appendChild(el);
      // `e`, the displayed circle; `ne`, its birth (entry fade)
      v = { grp, rings, el, col: null, nom: null, sub: null, e: { ...x.e }, t: tNow, ne: tNow };
      view.depots.set(x.cle, v);
    }
    // The displayed circle follows its target smoothly (time constant `ENVELOPPE.suivi`): a
    // session arriving or leaving, a circle changing size no longer jump from one frame to
    // the next; a new circle fades in.
    const e = v.e;
    // the bounded step: a slow frame (a rebuild) does not make the circle jump
    const trackingK = 1 - Math.exp(-Math.min(Math.max(0, tNow - v.t), 34) / ENVELOPE.suivi);
    v.t = tNow;
    for (const c of /** @type {('cx'|'cy'|'cz'|'r')[]} */ (['cx', 'cy', 'cz', 'r'])) e[c] += (x.e[c] - e[c]) * trackingK;
    const fade = Math.min(1, (tNow - v.ne) / ENVELOPE.fondu);
    if (v.fondu !== fade) { v.fondu = fade; v.rings.forEach((/** @type {Lib3d} */ r) => { r.material.opacity = r.material.userData.op0 * fade; }); v.el.style.opacity = fade < 1 ? String(fade * 0.85) : ''; }
    if (v.col !== x.col) {
      v.col = x.col;
      v.rings.forEach((/** @type {Lib3d} */ r) => { if (!r.userData.pbrMetal) r.material.color.set(x.col); });
      v.el.style.color = x.col;
      v.el.style.setProperty('--teinte', x.col);
    }
    if (v.nom !== x.nom || v.sub !== (x.sub || null)) {
      v.nom = x.nom; v.sub = x.sub || null;
      if (v.sub) appendAll(clear(v.el), [h('span', { class: 'gl-org-title', text: x.nom }), h('span', { class: 'gl-org-sub', text: v.sub })]);
      else v.el.textContent = x.nom;
    }
    v.rings.forEach((/** @type {Lib3d} */ r) => { if (r.isMesh && !r.userData.pbrMetal) r.visible = false; });   // the dashes alone
    v.grp.position.set(e.cx, e.cy, e.cz);
    v.grp.scale.setScalar(e.r);
    v.grp.quaternion.copy(cam.quaternion);
    // the name: at the top of the envelope seen from the camera
    top.set(0, 1, 0).applyQuaternion(cam.quaternion).multiplyScalar(e.r).add(v.grp.position);
    const front = top.clone().sub(cam.position).dot(camDir) > 0;
    v.el.classList.toggle('off', !front);
    if (front) {
      top.project(cam);
      const w = v.el.offsetWidth || 60, hN = v.el.offsetHeight || 14;
      if (v.el.offsetWidth) { v.el.__w = w; v.el.__h = hN; } // for framing
      // within the useful zone: never under a bar laid on the scene
      const z = currentZone(wL, hPx * 2);
      const x2 = Math.min(Math.max(((top.x + 1) / 2) * wL, 30), wL - 30);
      const y = Math.min(Math.max(((1 - top.y) / 2) * hPx * 2, z.haut + hN + 4), hPx * 2 - z.bas - 4);
      names.push({ v, x: x2, y, w, h: hN });
    }
  }
  // Names do not overlap: top to bottom, a name touching another moves below it.
  names.sort((a, b) => a.y - b.y);
  /** @type {NamePos[]} */
  const setOnes = [];
  for (const m of names) {
    for (let i = 0; i < 8; i++) {
      const q = setOnes.find(o => Math.abs(o.x - m.x) < (o.w + m.w) / 2 + 4 && m.y > o.y - o.h - 2 && m.y - m.h < o.y + 2);
      if (!q) break;
      m.y = q.y + m.h + 2;
    }
    setOnes.push(m);
    m.v.el.style.transform = `translate(${Math.round(m.x)}px, ${Math.round(m.y)}px) translate(-50%, -100%)`;
  }
}
