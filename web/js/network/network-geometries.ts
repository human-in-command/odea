
import { G5 } from './network-g5-pure.ts';
import { DA } from './network-style.ts';
import { graph } from './network-graph.ts';
import type { SceneGraph } from './network-style-3d.ts';

const view = graph as unknown as SceneGraph;

interface Geo3dBuilder {
  THREE: {
    SphereGeometry: new (r: number, w: number, h: number) => unknown;
    OctahedronGeometry: new (r: number) => unknown;
    TorusGeometry: new (r: number, t: number, rs: number, ts: number) => { rotateX(a: number): unknown };
    CylinderGeometry: new (rt: number, rb: number, h: number, rs: number) => { translate(x: number, y: number, z: number): unknown };
    PlaneGeometry: new (w: number, h: number) => { rotateX(a: number): unknown };
    IcosahedronGeometry: new (r: number, d: number) => unknown;
    EdgesGeometry: new (g: unknown) => { attributes: { position: { count: number } }; setAttribute(n: string, a: unknown): void };
    Vector3: new () => { fromBufferAttribute(a: unknown, i: number): void; distanceTo(b: unknown): number };
    BufferAttribute: new (arr: Float32Array, size: number) => unknown;
  };
}

export function buildGeometries(V: Geo3dBuilder) {
  view.geo = {
    sph: new V.THREE.SphereGeometry(1, 22, 16),
    octa: new V.THREE.OctahedronGeometry(1),
    ring: new V.THREE.TorusGeometry(1.55, 0.045, 8, 64),
    // Unit-height shaft with top at origin so y-scale sets column height directly.
    colonne: new V.THREE.CylinderGeometry(G5.columnRadius, G5.columnRadius, 1, 6).translate(0, -0.5, 0),
    anneauFil: new V.THREE.TorusGeometry(1, 0.05, 6, 48),
    socle: new V.THREE.PlaneGeometry(G5.columnRadius * 2 * DA.socle, G5.columnRadius * 2 * DA.socle).rotateX(-Math.PI / 2),
    orbite: new V.THREE.TorusGeometry(1, 0.018, 6, 96),
    ico: new V.THREE.IcosahedronGeometry(1, 1),
    wsph: new V.THREE.SphereGeometry(1, 14, 10),
    sphMetal: new V.THREE.SphereGeometry(0.85, 32, 24),
    ringMetal: new V.THREE.TorusGeometry(1.48, 0.088, 16, 72),
    meridianMetal: new V.THREE.TorusGeometry(1.2, 0.04, 12, 64),
    colCollar: new V.THREE.TorusGeometry(G5.columnRadius * 1.28, 0.24, 10, 32).rotateX(-Math.PI / 2),
    colCap: new V.THREE.TorusGeometry(G5.columnRadius * 1.08, 0.2, 10, 32).rotateX(-Math.PI / 2),
  };
  view.octaEdges = new V.THREE.EdgesGeometry(view.geo.octa);
  view.geo.colonneAretes = new V.THREE.EdgesGeometry(view.geo.colonne);
  // Precompute cumulative lineDistance so closed-thread dashes do not restart at each corner.
  {
    const pos = (view.octaEdges as { attributes: { position: { count: number } }; setAttribute(n: string, a: unknown): void }).attributes.position;
    const dist = new Float32Array(pos.count);
    const a = new V.THREE.Vector3(), b = new V.THREE.Vector3();
    for (let i = 0; i < pos.count; i += 2) {
      a.fromBufferAttribute(pos, i);
      b.fromBufferAttribute(pos, i + 1);
      dist[i] = i === 0 ? 0 : dist[i - 1];
      dist[i + 1] = dist[i] + a.distanceTo(b);
    }
    (view.octaEdges as { setAttribute(n: string, a: unknown): void }).setAttribute('lineDistance',
      new V.THREE.BufferAttribute(dist, 1));
  }
}
