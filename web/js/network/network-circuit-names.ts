import { CITY_CLOSE_PX } from './network-labels-pure.ts';
import { circuitHumanPolicy, circuitNameRank, circuitNamed, circuitOnImage, circuitSignOpacity, circuitSignPx, humanGround, pinnedShare, threadClearancePx } from './network-circuit-names-pure.ts';
import { CIRCUIT_HUMAN, CIRCUIT_VIA } from './network-circuit-tracks-pure.ts';
import { theHuman } from './network-city-rings.ts';
import { G5, columnHead } from './network-g5-measures-pure.ts';
import { graph } from './network-graph.ts';
import { toolOf } from './network-identity-pure.ts';
import { icosaSign } from './network-icons.ts';
import { paletteScene } from './network-palette.ts';
import { sessionSceneState } from './network-session-state.ts';
import { sessionTag } from './network-tags.ts';
import { icon } from './network-textures.ts';
import { NAME_GAP_PX, boxesOverlap, nameMayReturn, placeNames } from './network-view-names-pure.ts';
import { currentZone } from './network-zone.ts';
import { isHumanOnline } from '../participants/human-presence-pure.ts';
import { tp } from '../i18n/i18n-pure.ts';

const THREAD_HEAD = 12, THREAD_UP = 13, MARGIN = 4, STILL_SIGN = 0.72, FAR_SIGN = 0.25;
const CHOOSE_MS = 350;

type SizedEl = HTMLElement & { __size?: { key: string; w: number; h: number }; __on?: boolean };
interface CircuitNameNode {
  id: string;
  x: number;
  y: number;
  z: number;
  sess?: { session_id?: number; agent_type?: string; state?: string };
  invite?: boolean;
  teammate?: boolean;
  presence?: Parameters<typeof isHumanOnline>[0];
  __lit?: boolean;
  __width?: number;
  __head?: boolean;
  __rank?: number;
}
interface CircuitSprite {
  renderOrder: number;
  raycast: () => void;
  visible: boolean;
  scale: { set(x: number, y: number, z: number): void };
  position: { set(x: number, y: number, z: number): void };
  material: { depthTest: boolean; opacity: number };
}
interface CircuitNameVisual {
  n: CircuitNameNode;
  dim?: boolean;
  circuitSign?: CircuitSprite;
  grp: { visible: boolean; add(o: unknown): void };
}
interface CircuitVec3 {
  x: number;
  y: number;
  z: number;
  set(x: number, y: number, z: number): CircuitVec3;
  distanceTo(v: unknown): number;
  project(cam: unknown): CircuitVec3;
}
interface CircuitVec4 {
  applyMatrix4(m: unknown): CircuitVec4;
}
interface CircuitNameGraph {
  V: {
    THREE: {
      Sprite: new (m: unknown) => CircuitSprite;
      SpriteMaterial: new (o: Record<string, unknown>) => unknown;
      Vector3: new () => CircuitVec3;
      Vector4: new (x: number, y: number, z: number, w: number) => CircuitVec4;
    };
  };
  G: { camera(): { fov: number; position: unknown; matrixWorldInverse: unknown; projectionMatrix: unknown } };
  aviz: Map<string, CircuitNameVisual>;
  hviz?: Map<string, { sph?: { scale?: { x?: number } } }>;
  nodes: Map<string, CircuitNameNode>;
  hlNode?: { id: string } | null;
  nbrs?: Set<string>;
  sheetSession?: number | null;
  cityGoldIds?: Set<string>;
  circuitRinged?: Set<string>;
  cityRings?: Map<string, unknown>;
  circuitNear?: boolean;
  circuitLife?: { motions: Map<string, { sign?: string }> };
  circuitLeft?: Record<string, number>;
  circuitAsked?: string;
  circuitChoseAt?: number;
}
export interface PendingCircuitLabel {
  key: string;
  el: SizedEl;
  hum?: boolean;
  nx: number;
  ny: number;
  y: number;
}

// el: a label; returns its size, read again when what it shows changes.
function sizeOf(el: SizedEl): { w: number; h: number } {
  const hovered = el.classList.contains('hovered');
  const name = el.querySelector('.gl-name') as HTMLElement | null;
  const text = !hovered && name ? name.textContent : el.textContent;
  const sign = hovered ? name?.dataset.sign : undefined;
  const key = [el.className, el.dataset.circuit, el.dataset.ctxNature, text, sign].join('|');
  if (el.__size?.key !== key) el.__size = { key, w: el.offsetWidth || 60, h: el.offsetHeight || 16 };
  return el.__size;
}

function badge(g: CircuitNameGraph, tool: string, light: boolean) {
  return icon(`circuit-${tool}-${light ? 'light' : 'dark'}`, (ctx, m) => {
    const token = (name: string) => getComputedStyle(document.documentElement).getPropertyValue(`--view-icon-${name}`).trim();
    ctx.beginPath();
    for (let i = 0; i < 6; i++) ctx.lineTo(m + 56 * Math.sin(i * Math.PI / 3), m - 56 * Math.cos(i * Math.PI / 3));
    ctx.closePath();
    ctx.fillStyle = token('socle-bg');
    ctx.fill();
    ctx.lineWidth = 6;
    ctx.strokeStyle = token('socle-border');
    ctx.stroke();
    ctx.translate(m, m); ctx.scale(1.25, 1.25); ctx.translate(-m, -m);
    ctx.strokeStyle = ctx.fillStyle = token('sign');
    ctx.lineCap = ctx.lineJoin = 'round';
    icosaSign(ctx, tool, m);
  });
}

function signSprite(g: CircuitNameGraph, v: CircuitNameVisual) {
  if (v.circuitSign) return v.circuitSign;
  const T = g.V.THREE;
  const sprite = v.circuitSign = new T.Sprite(new T.SpriteMaterial({ map: badge(g, toolOf(v.n.sess!.agent_type!), !!paletteScene().clair),
    transparent: true, depthWrite: false, toneMapped: false }));
  sprite.renderOrder = 8;
  sprite.raycast = () => {};
  v.grp.add(sprite);
  return sprite;
}

function roofs(g: CircuitNameGraph, { width, height, top }: { width: number; height: number; top: number }, nameHeight: (key: string) => number) {
  const cam = g.G.camera(), T = g.V.THREE;
  const tan = Math.tan(cam.fov * Math.PI / 360), lift = columnHead(0).ts * 0.42;
  const at = new T.Vector3(), clip = (x: number, y: number, z: number) =>
    new T.Vector4(x, y, z, 1).applyMatrix4(cam.matrixWorldInverse).applyMatrix4(cam.projectionMatrix);
  const out = new Map<string, { radius: number; state: string; x: number; y: number; ahead: boolean }>();
  g.circuitNear = false;
  for (const v of g.aviz.values()) {
    const n = v.n;
    if (!n.sess || !Number.isFinite(n.x) || !v.grp.visible) continue;
    const roof = Math.max(0, n.y - lift);
    const radius = G5.columnRadius * (n.__width || 0) * (height / 2) / (Math.max(1, at.set(n.x, roof, n.z).distanceTo(cam.position)) * tan);
    const state = n.__lit ? 'working' : sessionSceneState(n as unknown as Parameters<typeof sessionSceneState>[0]) === 'hibernated' || n.sess.state === 'hibernated' ? 'hibernated' : 'rest';
    const sign = circuitSignPx(state, radius);
    let y = roof;
    if (radius >= CITY_CLOSE_PX) {
      g.circuitNear ||= Math.abs(at.set(n.x, roof, n.z).project(cam).x) < 1 && Math.abs(at.y) < 1 && at.z < 1;
      const room = top + nameHeight(n.id) + sign * 2 + 5;
      y = roof * pinnedShare(clip(n.x, 0, n.z) as unknown as Parameters<typeof pinnedShare>[0], clip(n.x, roof, n.z) as unknown as Parameters<typeof pinnedShare>[1], 1 - room / height * 2);
    }
    const sprite = signSprite(g, v);
    sprite.visible = sign > 0;
    if (sign) {
      const side = sign * 2 * at.set(n.x, y, n.z).distanceTo(cam.position) * 2 * tan / height;
      sprite.scale.set(side, side, 1);
      sprite.position.set(0, y + side * 0.42 - n.y, 0);
      sprite.material.depthTest = y === roof;
      const motionSign = g.circuitLife?.motions.get(n.id)?.sign;
      sprite.material.opacity = circuitSignOpacity(!!v.dim, state, motionSign, { far: FAR_SIGN, still: STILL_SIGN });
    }
    at.set(n.x, y, n.z).project(cam);
    out.set(n.id, { radius, state, x: (at.x + 1) / 2 * width, y: (1 - at.y) / 2 * height - sign * 2 - 5, ahead: at.z < 1 });
  }
  return out;
}

function sayState(el: HTMLElement, n: CircuitNameNode) {
  const name = el.querySelector('.gl-name') as HTMLElement | null;
  const sign = (graph as unknown as CircuitNameGraph).circuitLife?.motions.get(n.id)?.sign;
  if (name && sign) name.dataset.sign = tp(`net.sign_${sign}`);
}

export function resolveCircuitNames(
  pending: PendingCircuitLabel[],
  width: number,
  height: number,
  hover: string | null | undefined,
  plates: { g: number; d: number; h2: number; b: number }[],
) {
  const g = graph as unknown as CircuitNameGraph, now = performance.now();
  const leftAt = g.circuitLeft || (g.circuitLeft = {});
  const zone = currentZone(width, height), top = zone.haut + MARGIN;
  const chosen = g.hlNode?.id, meId = theHuman()?.id;
  for (const p of pending) {
    const n = g.nodes.get(p.key);
    if (!n) continue;
    const hovered = p.key === hover;
    const wasHovered = p.el.classList.contains('hovered');
    p.el.classList.toggle('hovered', hovered);
    if (hovered && !wasHovered && n?.sess && p.el.dataset.sig) sessionTag(p.el, n.sess as unknown as Parameters<typeof sessionTag>[1]);
    delete p.el.dataset.tie;
    p.el.style.overflow = 'hidden';
  }
  const sizes = new Map(pending.map((p) => [p.key, sizeOf(p.el)]));
  const towers = roofs(g, { width, height, top }, (key) => sizes.get(key)?.h || 16);
  const cam = g.G.camera(), tan = Math.tan(cam.fov * Math.PI / 360), at = new g.V.THREE.Vector3();
  const names = [], humans = [];
  for (const p of pending) {
    const n = g.nodes.get(p.key), { w, h } = sizes.get(p.key) as { w: number; h: number };
    if (!n) continue;
    const tower = towers.get(p.key);
    const picked = p.key === hover || p.key === chosen || (g.sheetSession != null && n.sess?.session_id === g.sheetSession);
    const near = !!g.nbrs?.has(p.key);
    let x = p.nx, y = p.ny - THREAD_UP, kind: Parameters<typeof circuitNamed>[0]['kind'], radius;
    const isMe = !!p.hum && (meId ? p.key === meId : !n.invite && !n.teammate);
    const humanPolicy = p.hum ? circuitHumanPolicy({
      isMe, invite: !!n.invite, teammate: !!n.teammate, online: isHumanOnline(n.presence),
      picked: p.key === hover || p.key === chosen, near, shown: !!p.el.__on, width,
    }) : null;
    if (p.hum) { kind = 'human'; y = p.y; radius = 0; }
    else if (tower) {
      ({ x, y, radius } = tower);
      kind = tower.state === 'working' ? 'working' : n.__head && n.__rank! > 0 ? 'lead' : tower.state as Parameters<typeof circuitNamed>[0]['kind'];
      sayState(p.el, n);
    } else {
      const dist = Math.max(1, at.set(n.x, n.y, n.z).distanceTo(cam.position));
      radius = THREAD_HEAD * (height / 2) / (dist * tan);
      y = p.ny - threadClearancePx(CIRCUIT_VIA.out, dist, tan, height, THREAD_UP, 6);
      kind = g.cityGoldIds?.has(p.key) ? 'human' : 'thread';
    }
    p.el.dataset.circuit = humanPolicy ? humanPolicy.datasetCircuit : kind;
    const drawn = p.hum || !!tower || !!g.circuitRinged?.has(p.key) || !!g.cityRings?.has(p.key);
    const gone = !!p.hum && !circuitOnImage(at.set(n.x, n.y, n.z).project(cam));
    const named = humanPolicy ? humanPolicy.named
      : circuitNamed({ kind, radius, picked: picked || (near && !!chosen), unrelated: !!chosen && !near, drawn });
    const left = Math.min(Math.max(x - w / 2, MARGIN), width - w - MARGIN);
    const forced = humanPolicy ? humanPolicy.forced : (p.key === hover || p.key === chosen);
    const out = gone || y > height - zone.bas || (!forced && (x < 0 || x > width)) || (!forced && (y - h < top - 1 || (tower && !tower.ahead)));
    if (isMe && named && !out) humans.push(p);
    names.push({ id: p.key, el: p.el, forced, on: named && !out, box: { x: left, y: forced ? Math.max(top, y - h) : y - h, w, h },
      rank: humanPolicy ? humanPolicy.rank : circuitNameRank({ kind, picked, near, level: n.__rank || 0, threads: n.__width || 0, shown: !!p.el.__on }) });
  }
  names.sort((a, b) => b.rank - a.rank);
  const ground = humans.flatMap((p) => {
    const n = g.nodes.get(p.key);
    if (!n) return [];
    const world = Math.max(g.hviz?.get(p.key)?.sph?.scale?.x || 0, CIRCUIT_HUMAN * 1.8);
    return [humanGround(p.nx, p.ny, world, Math.max(1, at.set(n.x, n.y, n.z).distanceTo(cam.position)), tan, height)];
  });
  const taken = [...plates.map((q) => ({ x: q.g, y: q.h2, w: q.d - q.g, h: q.b - q.h2 })), ...ground, ...names.filter((n) => n.forced && n.on).map((n) => n.box)];
  const free = names.filter((n) => n.on && !n.forced && !taken.some((box) => boxesOverlap(box, n.box, NAME_GAP_PX)));
  const asked = `${hover}|${chosen}|${pending.length}`;
  const choose = asked !== g.circuitAsked || now - g.circuitChoseAt! >= CHOOSE_MS;
  if (choose) { g.circuitAsked = asked; g.circuitChoseAt = now; }
  const placed = new Set(choose ? placeNames(free, leftAt, now) : names.filter((n) => n.on && !n.forced && n.el.__on).map((n) => n.id));
  for (const name of names) {
    const on = name.forced ? name.on : placed.has(name.id);
    const { el, box } = name;
    if (el.__on && !on && nameMayReturn(leftAt[name.id], now)) leftAt[name.id] = now;
    el.__on = on;
    el.style.transition = on ? 'opacity .12s' : 'none';
    el.style.opacity = on ? '' : '0';
    if (on) el.style.transform = `translate(${Math.round(box.x + box.w / 2)}px, ${Math.round(box.y + box.h)}px) translate(-50%, -100%)`;
  }
}
