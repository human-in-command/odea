import { installFakeDom } from './network-test-helpers.mjs';

export async function mountElectrons({ reducedMotion = false } = {}) {
  installFakeDom({ mediaMatches: () => reducedMotion });
  globalThis.document.hidden = true;
  const js = '../../../web/js/network/';
  const { graph } = await import(`${js}network-graph.ts`);
  const scene = await import(`${js}network-graph.ts`);
  const renders = await import(`${js}network-renders.ts`);
  const electrons = await import(`${js}network-electrons.ts`);
  const { tracking } = await import(`${js}network-tracking.ts`);
  const timeline = await import(`${js}network-timeline.ts`);
  const { createQueue, createWaiter, createReread } = await import(`${js}network-pure.ts`);
  const noop = () => {};
  scene.setSceneCtx(new Proxy({}, { get: () => () => Promise.resolve() }));
  renders.selectRendered('circuit');

  class Mesh {
    constructor(geometry, material) { this.geometry = geometry; this.material = material; }
  }
  const THREE = {
    Mesh,
    DoubleSide: 2,
    BufferGeometry: class { constructor() { this.attributes = {}; }
      setAttribute(k, v) { this.attributes[k] = v; } dispose() {} },
    Float32BufferAttribute: class { constructor(array) { this.array = array; } },
    MeshBasicMaterial: class { constructor(o) { Object.assign(this, o); } dispose() {} },
    MeshStandardMaterial: class { constructor(o) { Object.assign(this, o); } dispose() {} },
    Color: class { constructor(v) { this.r = v; this.g = 1; this.b = 1; } lerp() { return this; }
      clone() { return new THREE.Color(this.r); } multiplyScalar() { return this; }
      getHexString() { return String(this.r); } },
    ShaderMaterial: class { constructor(o) { Object.assign(this, o); } dispose() {} },
  };
  const clock = { now: 1_000_000 };
  Date.now = () => clock.now;

  const entries = new Map();
  const finder = (held) => (_, code) => held.get(code);

  function reset() {
    entries.clear();
    Object.assign(graph, { V: { THREE }, G: { scene: () => ({ add: noop, remove: noop }) },
      nodes: new Map(), links: new Map(), find: finder(entries), byHum: new Map(), invites: [],
      circuitHubs: new Map([['t:88', { x: 0, z: 0 }]]), circuitWays: new Map(),
      circuitMessages: [], ringColors: null, netEnds: new Map(), circuitGoldIds: null });
    graph.nodes.set('t:88', { id: 't:88', fil: { id: 88 }, x: 0, y: 0, z: 0 });
    Object.assign(tracking, { deliveries: null, file: createQueue(), waiter: createWaiter(),
      relecture: createReread(), allumage: new Map() });
  }

  function seat(code, more = {}) {
    const node = { id: `s:${code}`, sess: { code, is_mine: true, state: 'active', ...more }, x: 100, y: 0, z: 0 };
    graph.nodes.set(node.id, node);
    entries.set(code, { s: node.sess, node });
    graph.links.set(`t88|${node.id}`, { source: node, target: graph.nodes.get('t:88'), __tid: 88 });
    return node;
  }

  const message = (id, code, more = {}) => ({ id, thread_id: 88, session_code: code, kind: 'message', ...more });
  const receipt = (code, upto) => ({ session_code: code, thread_id: 88, upto });
  function read(items = [], deliveries = []) {
    electrons.networkActivity({ items, deliveries, last_id: 100 }, !tracking.deliveries);
  }
  function frame(ms = 0) {
    clock.now += ms;
    electrons.drawElectrons();
    return graph.circuitMessages.filter((m) => m.renderOrder === 5.2);
  }
  async function layTracks(rendering) {
    const { drawCircuitThreads } = await import(`${js}network-circuit-threads.ts`);
    renders.selectRendered(rendering);
    Object.assign(graph, { ringColors: null, circuitRouter: null, circuitLines: [], circuitGold: null,
      circuitLinesSig: '', netEnds: null, hlNode: null, tviz: new Map(), aviz: new Map(), hviz: new Map(),
      circuitBoard: new Map([['t:88', { pad: false, sig: 's:a@0', tracks: [{ end: 's:a',
        points: [{ x: 0, z: 0 }, { x: 100, z: 0 }] }] }]]) });
    drawCircuitThreads();
    renders.selectRendered('circuit');
    return graph.ringColors;
  }
  return { graph, electrons, layTracks, timeline, reset, seat, message, receipt, read, frame };
}
