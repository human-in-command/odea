/*
 * Odea v2 — the user's interface, network-perimeter.js:
 * the perimeter drawn on the ground of the Network islands layout: my golden dashed circle,
 * the team quarters, the circles of each person and the dotted circle of the organization.
 * Owner of the ground objects of the perimeter (`graph.perimetre`).
 *
 * Native ES module, no build tool; entry point and loading rules: app.js.
 */

import { G5 } from './network-g5-pure.js';
import { graph } from './network-graph.js';
import { h } from '../core/core.js';
import { paletteScene } from './network-palette.js';
import { quarterPlate } from './network-plates.js';
import { tp } from '../i18n/i18n-pure.js';

const view = /** @type {import('./network-style-3d.js').SceneGraph} */ (/** @type {unknown} */ (graph));   // see `SceneGraph`

/** @typedef {import('./network-style-3d.js').Lib3d} Lib3d */
/** @typedef {{ V: {THREE: Lib3d}, P: ReturnType<typeof paletteScene>, b2Grp: Lib3d, basic: (o: object) => Lib3d, neutral: (o: Lib3d) => Lib3d, goldCol: string, alaCol: string, orgCol: string }} PerimeterCtx */
/**
 * What this module draws of the perimeter `network-g5-perimeter-pure.js` computes.
 * @typedef {object} Perimeter
 * @property {number} myCircleR
 * @property {number} orgR
 * @property {{name?: string, aStart: number, aEnd: number, aMid: number, rIn: number, rOut: number}[]} quarters
 * @property {{x: number, z: number, r: number, standalone?: boolean}[]} satellites
 * @property {{name?: string}|null} [organization]
 */

/**
 * 1. Subtle golden dashed circle around my own repositories.
 * @param {PerimeterCtx} c
 * @param {Perimeter} b2
 */
function drawMyRing(c, b2) {
  const { V, b2Grp, P, neutral, goldCol } = c;
  const pts = [];
  for (let i = 0; i < 160; i++) {
    const a = (i / 160) * Math.PI * 2;
    pts.push(new V.THREE.Vector3(Math.cos(a) * b2.myCircleR, 0.36, Math.sin(a) * b2.myCircleR));
  }
  const myRing = neutral(new V.THREE.LineLoop(
    new V.THREE.BufferGeometry().setFromPoints(pts),
    new V.THREE.LineDashedMaterial({
      color: goldCol, transparent: true, opacity: P.clair ? 0.56 : 0.50,
      dashSize: 3.5, gapSize: 5.5, depthWrite: false,
    }),
  ));
  myRing.computeLineDistances();
  myRing.renderOrder = -1;
  b2Grp.add(myRing);
}

/**
 * 2. Annular sector quarters for each team I belong to.
 * @param {PerimeterCtx} c
 * @param {Perimeter} b2
 * @param {boolean} showTeams
 */
function drawQuarters(c, b2, showTeams) {
  const { V, b2Grp, P, basic, neutral, alaCol } = c;
  if (showTeams) {
    for (const q of b2.quarters) {
      const segs = Math.max(24, Math.ceil((q.aEnd - q.aStart) * 32));
      const verts = [];
      for (let i = 0; i < segs; i++) {
        const a0 = q.aStart + (i / segs) * (q.aEnd - q.aStart);
        const a1 = q.aStart + ((i + 1) / segs) * (q.aEnd - q.aStart);
        const c0 = Math.cos(a0), s0 = Math.sin(a0);
        const c1 = Math.cos(a1), s1 = Math.sin(a1);
        verts.push(
          c0 * q.rIn, 0.24, s0 * q.rIn,
          c0 * q.rOut, 0.24, s0 * q.rOut,
          c1 * q.rOut, 0.24, s1 * q.rOut,
          c0 * q.rIn, 0.24, s0 * q.rIn,
          c1 * q.rOut, 0.24, s1 * q.rOut,
          c1 * q.rIn, 0.24, s1 * q.rIn,
        );
      }
      const wGeo = new V.THREE.BufferGeometry();
      wGeo.setAttribute('position', new V.THREE.Float32BufferAttribute(verts, 3));
      const wedge = neutral(new V.THREE.Mesh(
        wGeo,
        basic({ color: alaCol, opacity: P.clair ? 0.06 : 0.015, side: V.THREE.DoubleSide, forceSinglePass: true }),
      ));
      wedge.renderOrder = -3;
      wedge.userData.quarter = q;
      b2Grp.add(wedge);

      // Subtle radial & arc hairline borders.
      const borderPts = [];
      for (let i = 0; i <= segs; i++) {
        const a = q.aStart + (i / segs) * (q.aEnd - q.aStart);
        borderPts.push(new V.THREE.Vector3(Math.cos(a) * q.rOut, 0.34, Math.sin(a) * q.rOut));
      }
      for (let i = segs; i >= 0; i--) {
        const a = q.aStart + (i / segs) * (q.aEnd - q.aStart);
        borderPts.push(new V.THREE.Vector3(Math.cos(a) * q.rIn, 0.34, Math.sin(a) * q.rIn));
      }
      const border = neutral(new V.THREE.LineLoop(
        new V.THREE.BufferGeometry().setFromPoints(borderPts),
        new V.THREE.LineBasicMaterial({
          color: alaCol, transparent: true, opacity: P.clair ? 0.38 : 0.30, depthWrite: false,
        }),
      ));
      border.renderOrder = -2;
      border.userData.quarter = q;
      b2Grp.add(border);

      // Team name badge cleanly outside the outer arc edge of the quarter.
      if (q.name) {
        const badgeCol = P.vif;
        const { t, W, H, px } = quarterPlate(q.name, badgeCol);
        const kp = (G5.plateFont * 0.92) / px;
        const badge = neutral(new V.THREE.Sprite(new V.THREE.SpriteMaterial({
          map: t, transparent: true, depthTest: false, depthWrite: false,
        })));
        // the name runs outward from the quarter, never over the islands
        badge.center.set(0.5 - 0.5 * Math.cos(q.aMid), 0.5);
        const rBadge = q.rOut + 14;
        badge.position.set(Math.cos(q.aMid) * rBadge, 2.0, Math.sin(q.aMid) * rBadge);
        badge.scale.set(W * kp, H * kp, 1);
        badge.renderOrder = 10;
        badge.userData.quarter = q;
        b2Grp.add(badge);
        view.b2Badges.push({ sprite: badge, w: W * kp, h: H * kp });
      }
    }
  }
}

/**
 * 3. Per-person satellite circles on the perimeter.
 * @param {PerimeterCtx} c
 * @param {Perimeter} b2
 * @param {boolean} showTeams
 */
function drawSatellites(c, b2, showTeams) {
  const { V, b2Grp, P, basic, neutral, goldCol, alaCol } = c;
  for (const sat of b2.satellites) {
    if (!showTeams && !sat.standalone) continue;
    const satDisc = neutral(new V.THREE.Mesh(
      new V.THREE.CircleGeometry(sat.r, 64),
      basic({ color: alaCol, opacity: P.clair ? 0.045 : 0.014 }),
    ));
    satDisc.rotation.x = -Math.PI / 2;
    satDisc.position.set(sat.x, 0.28, sat.z);
    satDisc.renderOrder = -2;
    satDisc.userData.disc = sat;
    b2Grp.add(satDisc);

    const satPts = [];
    for (let i = 0; i < 96; i++) {
      const a = (i / 96) * Math.PI * 2;
      satPts.push(new V.THREE.Vector3(sat.x + Math.cos(a) * sat.r, 0.38, sat.z + Math.sin(a) * sat.r));
    }
    const satRing = neutral(new V.THREE.LineLoop(
      new V.THREE.BufferGeometry().setFromPoints(satPts),
      new V.THREE.LineDashedMaterial({
        color: goldCol, transparent: true, opacity: P.clair ? 0.52 : 0.45,
        dashSize: 2.2, gapSize: 4.2, depthWrite: false,
      }),
    ));
    satRing.computeLineDistances();
    satRing.renderOrder = -1;
    satRing.userData.disc = sat;
    b2Grp.add(satRing);
  }
}

/**
 * 4. Outer organization dotted ring + top badge (no counters).
 * @param {PerimeterCtx} c
 * @param {Perimeter} b2
 * @param {boolean} showOrg
 */
function drawOrgRing(c, b2, showOrg) {
  const { V, b2Grp, P, neutral, orgCol } = c;
  if (showOrg && b2.organization) {
    const orgPts = [];
    for (let i = 0; i < 200; i++) {
      const a = (i / 200) * Math.PI * 2;
      orgPts.push(new V.THREE.Vector3(Math.cos(a) * b2.orgR, 0.32, Math.sin(a) * b2.orgR));
    }
    const orgRing = neutral(new V.THREE.LineLoop(
      new V.THREE.BufferGeometry().setFromPoints(orgPts),
      new V.THREE.LineDashedMaterial({
        color: orgCol, transparent: true, opacity: P.clair ? 0.62 : 0.55,
        dashSize: 3.5, gapSize: 7.5, depthWrite: false,
      }),
    ));
    orgRing.computeLineDistances();
    orgRing.renderOrder = -2;
    b2Grp.add(orgRing);

    if (view.labelLayer && !view.b2OrgEl) {
      const el = h('span', {
        class: 'glabel depot organisation',
        text: tp('net.org_halo_title', { name: b2.organization.name }),
      });
      el.style.color = orgCol;
      el.style.setProperty('--teinte', orgCol);
      view.labelLayer.appendChild(el);
      view.b2OrgEl = el;
    }
  }
}

/**
 * The perimeter on the ground: my golden dashed circle, the team quarters, the circle of each
 * person, and the dotted circle of the organization.
 * @param {Perimeter} b2 @param {boolean} showTeams @param {boolean} showOrg
 */
export function drawPerimeter(b2, showTeams, showOrg) {
  const V = view.V, scene = view.G.scene(), P = paletteScene();
  const basic = (/** @type {object} */ o) => new V.THREE.MeshBasicMaterial({ transparent: true, depthWrite: false, ...o });
  const neutral = (/** @type {Lib3d} */ o) => { o.raycast = () => {}; return o; };
  const b2Grp = new V.THREE.Group();
  const goldCol = P.humain.de;
  const alaCol = P.vif;
  const orgCol = P.fil.actif;
  /** @type {PerimeterCtx} */
  const c = { V, P, b2Grp, basic, neutral, goldCol, alaCol, orgCol };
  drawMyRing(c, b2);
  drawQuarters(c, b2, showTeams);
  drawSatellites(c, b2, showTeams);
  drawOrgRing(c, b2, showOrg);

  scene.add(b2Grp);
  view.iles.push({ il: null, grp: b2Grp, perimeter: { showTeams, showOrg } });
}
