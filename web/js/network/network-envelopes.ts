
import { $, appendAll, clear, h } from '../core/core.ts';
import { activeLayers } from './network-links.ts';
import { currentZone } from './network-zone.ts';
import { editorialSilverMat } from './network-metal.ts';
import { graph } from './network-graph.ts';
import { radiusOf } from './network-sizes.ts';
import { nodeVisibleUnderLayers, organizationSummary, teamGroups } from '../threads/share-pure.ts';
import { paletteScene } from './network-palette.ts';
import { tn, tp } from '../i18n/i18n-pure.ts';

import type { SceneGraph } from './network-facts.ts';
import type { SizedNode } from './network-sizes.ts';
import type { SharingOverview, TeamGroup } from '../threads/share-pure.ts';

const COLOR_TEAM = () => paletteScene().equipe;
// Outline opacity only (no fill); tracking and entry fade durations in ms.
const RING_REPO = 0.4;
const ENVELOPE = { suivi: 110, fondu: 500 };
const MARGIN_TEAM = 18;
const MARGIN_ORG = 42;

type PlacedNode = SizedNode & { x: number; y: number; z: number };
type EnvelopeCircle = { cx: number; cy: number; cz: number; r: number };

interface EnvelopeOut {
  cle: string;
  e: EnvelopeCircle;
  col: string;
  nom: string;
  sub?: string | null;
  equipe: boolean;
  organisation?: boolean;
}

interface EnvelopeRing {
  isMesh?: boolean;
  visible: boolean;
  raycast: () => void;
  renderOrder: number;
  userData: { pbrMetal?: boolean };
  computeLineDistances?: () => void;
  material: {
    opacity: number;
    userData: { op0?: number };
    color: { set(c: string): void };
    dispose(): void;
  };
}

interface EnvelopeGroup {
  position: { set(x: number, y: number, z: number): void };
  scale: { setScalar(s: number): void };
  quaternion: { copy(q: unknown): void };
  add(o: unknown): void;
}

interface EnvelopeView {
  grp: EnvelopeGroup;
  rings: EnvelopeRing[];
  el: HTMLElement & { __w?: number; __h?: number };
  col: string | null;
  nom: string | null;
  sub: string | null;
  e: EnvelopeCircle;
  t: number;
  ne: number;
  fondu?: number;
}

interface NamePos {
  v: EnvelopeView;
  x: number;
  y: number;
  w: number;
  h: number;
}

interface EnvelopeVec3 {
  x: number;
  y: number;
  z: number;
  set(x: number, y: number, z: number): EnvelopeVec3;
  applyQuaternion(q: unknown): EnvelopeVec3;
  multiplyScalar(s: number): EnvelopeVec3;
  add(v: unknown): EnvelopeVec3;
  clone(): EnvelopeVec3;
  sub(v: unknown): EnvelopeVec3;
  dot(v: unknown): number;
  project(cam: unknown): EnvelopeVec3;
}

type EnvelopeGraph = Omit<SceneGraph, 'V' | 'G'> & {
  depots?: Map<string, EnvelopeView>;
  dernierOv?: SharingOverview | null;
  g5?: { b2?: unknown } | null;
  V: {
    THREE: {
      Vector3: new (x?: number, y?: number, z?: number) => EnvelopeVec3;
      Group: new () => EnvelopeGroup;
      BufferGeometry: new () => { setFromPoints(pts: unknown[]): unknown };
      LineLoop: new (g: unknown, m: unknown) => EnvelopeRing;
      LineDashedMaterial: new (o: Record<string, unknown>) => unknown;
      Mesh: new (g: unknown, m: unknown) => EnvelopeRing;
      TorusGeometry: new (r: number, t: number, rs: number, ts: number) => unknown;
    };
  };
  G: { scene(): { add(o: unknown): void; remove(o: unknown): void } };
};

const view = graph as unknown as EnvelopeGraph;

function orgEnvelope(nodes: Iterable<PlacedNode>): EnvelopeCircle | null {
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

function teamEnvelope(g: TeamGroup<PlacedNode>): EnvelopeCircle {
  const d = g.nodes.map(n => Math.hypot(n.x - g.cx, n.y - g.cy, n.z - g.cz) + radiusOf(n)).sort((a, b) => a - b);
  const q3 = d[Math.min(d.length - 1, Math.floor(d.length * 0.75))];
  return { cx: g.cx, cy: g.cy, cz: g.cz, r: Math.min(d[d.length - 1], q3 * 1.5) + MARGIN_TEAM };
}

export function envelopes(): EnvelopeOut[] {
  // In G5 sharing mode, ground-plane rings replace billboard envelopes inside updateIslands.
  if (view.g5 && view.g5.b2) return [];
  const out: EnvelopeOut[] = [];
  const layers = activeLayers(view.dernierOv);
  if (layers && nodeVisibleUnderLayers({ type: 'team' }, layers)) {
    for (const [id, g] of teamGroups(graph.nodes.values() as Iterable<PlacedNode>)) {
      out.push({ cle: `e:${id}`, e: teamEnvelope(g), col: COLOR_TEAM(), nom: g.label, equipe: true });
    }
  }
  if (layers && nodeVisibleUnderLayers({ type: 'organization' }, layers)) {
    const org = organizationSummary(view.dernierOv);
    const e = org ? orgEnvelope(graph.nodes.values() as Iterable<PlacedNode>) : null;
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

export function updateEnvelopes(cam: { quaternion: unknown; position: unknown }, camDir: unknown, hPx: number, wL: number) {
  const V = view.V, scene = view.G.scene();
  if (!view.depots) view.depots = new Map();
  const list = envelopes();
  const views = new Set(list.map(x => x.cle));
  for (const [key, v] of view.depots) {
    if (views.has(key)) continue;
    scene.remove(v.grp); v.rings.forEach((r) => r.material.dispose()); v.el.remove();
    view.depots.delete(key);
  }
  const top = new V.THREE.Vector3();
  const names: NamePos[] = [];
  const tNow = performance.now();
  for (const x of list) {
    let v = view.depots.get(x.cle);
    if (!v) {
      const grp = new V.THREE.Group();
      const rings: EnvelopeRing[] = [1].map((r) => {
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
        ring.computeLineDistances!();
        ring.material.userData.op0 = ring.material.opacity;
        ring.raycast = () => {}; ring.renderOrder = x.organisation ? -2 : -1;
        grp.add(ring);
        return ring;
      });
      if (paletteScene().editorial && (x.organisation || x.equipe)) {
        const metalRing = new V.THREE.Mesh(
          new V.THREE.TorusGeometry(1, x.organisation ? 0.008 : 0.006, 10, 128),
          editorialSilverMat(V as unknown as Parameters<typeof editorialSilverMat>[0], { opacity: x.organisation ? 0.58 : 0.68, depthWrite: false }),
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
      const el = h('span', { class: cls }) as HTMLElement & { __w?: number; __h?: number };
      if (view.labelLayer) view.labelLayer.appendChild(el);
      v = { grp, rings, el, col: null, nom: null, sub: null, e: { ...x.e }, t: tNow, ne: tNow };
      view.depots.set(x.cle, v);
    }
    const e = v.e;
    // Bounded delta prevents envelope jump on slow rebuild frames.
    const trackingK = 1 - Math.exp(-Math.min(Math.max(0, tNow - v.t), 34) / ENVELOPE.suivi);
    v.t = tNow;
    for (const c of ['cx', 'cy', 'cz', 'r'] as const) e[c] += (x.e[c] - e[c]) * trackingK;
    const fade = Math.min(1, (tNow - v.ne) / ENVELOPE.fondu);
    if (v.fondu !== fade) { v.fondu = fade; v.rings.forEach((r) => { r.material.opacity = r.material.userData.op0! * fade; }); v.el.style.opacity = fade < 1 ? String(fade * 0.85) : ''; }
    if (v.col !== x.col) {
      v.col = x.col;
      v.rings.forEach((r) => { if (!r.userData.pbrMetal) r.material.color.set(x.col); });
      v.el.style.color = x.col;
      v.el.style.setProperty('--teinte', x.col);
    }
    if (v.nom !== x.nom || v.sub !== (x.sub || null)) {
      v.nom = x.nom; v.sub = x.sub || null;
      if (v.sub) appendAll(clear(v.el), [h('span', { class: 'gl-org-title', text: x.nom }), h('span', { class: 'gl-org-sub', text: v.sub })]);
      else v.el.textContent = x.nom;
    }
    v.rings.forEach((r) => { if (r.isMesh && !r.userData.pbrMetal) r.visible = false; });
    v.grp.position.set(e.cx, e.cy, e.cz);
    v.grp.scale.setScalar(e.r);
    v.grp.quaternion.copy(cam.quaternion);
    top.set(0, 1, 0).applyQuaternion(cam.quaternion).multiplyScalar(e.r).add(v.grp.position);
    const front = top.clone().sub(cam.position).dot(camDir) > 0;
    v.el.classList.toggle('off', !front);
    if (front) {
      top.project(cam);
      const w = v.el.offsetWidth || 60, hN = v.el.offsetHeight || 14;
      if (v.el.offsetWidth) { v.el.__w = w; v.el.__h = hN; }
      // Clamp inside safe zone clear of scene bars.
      const z = currentZone(wL, hPx * 2);
      const x2 = Math.min(Math.max(((top.x + 1) / 2) * wL, 30), wL - 30);
      const y = Math.min(Math.max(((1 - top.y) / 2) * hPx * 2, z.haut + hN + 4), hPx * 2 - z.bas - 4);
      names.push({ v, x: x2, y, w, h: hN });
    }
  }
  // Push colliding labels downward top-to-bottom.
  names.sort((a, b) => a.y - b.y);
  const setOnes: NamePos[] = [];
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
