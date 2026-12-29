
import { G5 } from './network-g5-pure.ts';
import { graph } from './network-graph.ts';
import { h } from '../core/core.ts';
import { paletteScene } from './network-palette.ts';
import { quarterPlate } from './network-plates.ts';
import { tp } from '../i18n/i18n-pure.ts';

import type { SceneGraph } from './network-style-3d.ts';

interface PerimeterObj {
  raycast: () => void;
  computeLineDistances(): void;
  renderOrder: number;
  userData: Record<string, unknown>;
  rotation: { x: number };
  position: { set(x: number, y: number, z: number): void };
  scale: { set(x: number, y: number, z: number): void };
  center: { set(x: number, y: number): void };
}
interface PerimeterThree {
  Vector3: new (x: number, y: number, z: number) => unknown;
  BufferGeometry: new () => { setFromPoints(pts: unknown[]): unknown; setAttribute(n: string, a: unknown): void };
  Float32BufferAttribute: new (arr: number[], size: number) => unknown;
  LineLoop: new (g: unknown, m: unknown) => PerimeterObj;
  LineDashedMaterial: new (o: Record<string, unknown>) => unknown;
  LineBasicMaterial: new (o: Record<string, unknown>) => unknown;
  MeshBasicMaterial: new (o: Record<string, unknown>) => unknown;
  Mesh: new (g: unknown, m: unknown) => PerimeterObj;
  CircleGeometry: new (r: number, s: number) => unknown;
  Sprite: new (m: unknown) => PerimeterObj;
  SpriteMaterial: new (o: Record<string, unknown>) => unknown;
  Group: new () => { add(o: unknown): void };
  DoubleSide: unknown;
}
type PerimeterGraph = Omit<SceneGraph, 'V' | 'G'> & {
  V: { THREE: PerimeterThree };
  G: { scene(): { add(o: unknown): void } };
};

const view = graph as unknown as PerimeterGraph;

interface PerimeterCtx {
  V: { THREE: PerimeterThree };
  P: ReturnType<typeof paletteScene>;
  b2Grp: { add(o: unknown): void };
  basic: (o: Record<string, unknown>) => unknown;
  neutral: (o: PerimeterObj) => PerimeterObj;
  goldCol: string;
  alaCol: string;
  orgCol: string;
}

export interface Perimeter {
  myCircleR: number;
  orgR: number;
  quarters: { name?: string; aStart: number; aEnd: number; aMid: number; rIn: number; rOut: number }[];
  satellites: { x: number; z: number; r: number; standalone?: boolean }[];
  organization?: { name?: string } | null;
}

function drawMyRing(c: PerimeterCtx, b2: Perimeter) {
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

function drawQuarters(c: PerimeterCtx, b2: Perimeter, showTeams: boolean) {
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

      if (q.name) {
        const badgeCol = P.vif;
        const { t, W, H, px } = quarterPlate(q.name, badgeCol);
        const kp = (G5.plateFont * 0.92) / px;
        const badge = neutral(new V.THREE.Sprite(new V.THREE.SpriteMaterial({
          map: t, transparent: true, depthTest: false, depthWrite: false,
        })));
        // Anchor outward from quarter edge so labels expand away from islands.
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

function drawSatellites(c: PerimeterCtx, b2: Perimeter, showTeams: boolean) {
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

function drawOrgRing(c: PerimeterCtx, b2: Perimeter, showOrg: boolean) {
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

export function drawPerimeter(b2: Perimeter, showTeams: boolean, showOrg: boolean) {
  const V = view.V, scene = view.G.scene(), P = paletteScene();
  const basic = (o: Record<string, unknown>) => new V.THREE.MeshBasicMaterial({ transparent: true, depthWrite: false, ...o });
  const neutral = (o: PerimeterObj) => { o.raycast = () => {}; return o; };
  const b2Grp = new V.THREE.Group();
  const goldCol = P.humain.de;
  const alaCol = P.vif;
  const orgCol = P.fil.actif;
  const c: PerimeterCtx = { V, P, b2Grp, basic, neutral, goldCol, alaCol, orgCol };
  drawMyRing(c, b2);
  drawQuarters(c, b2, showTeams);
  drawSatellites(c, b2, showTeams);
  drawOrgRing(c, b2, showOrg);

  scene.add(b2Grp);
  view.iles.push({ il: null, grp: b2Grp, perimeter: { showTeams, showOrg } });
}
