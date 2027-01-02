import { CIRCUIT_CLOSE_PX } from './network-labels-pure.ts';
import {
  circuitHumanPolicy, circuitNameRank, circuitNamed, circuitNamesCacheHit, circuitOnImage,
  circuitSignOpacity, circuitSignPx, humanGround, nextCircuitNamesDueMs, pinnedShare, threadClearancePx,
} from './network-circuit-names-pure.ts';
import type {
  CircuitCameraSnapshot, CircuitMatrixSnapshot, CircuitNamesCache, CircuitNamesSnapshot,
  CircuitPendingSnapshot, CircuitPlateSnapshot, CircuitTowerSnapshot,
} from './network-circuit-names-pure.ts';
import { CIRCUIT_HUMAN, CIRCUIT_VIA } from './network-circuit-tracks-pure.ts';
import { theHuman } from './network-circuit-human.ts';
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
import { currentAppLanguage, tp } from '../i18n/i18n-pure.ts';

const THREAD_HEAD = 12, THREAD_UP = 13, MARGIN = 4, STILL_SIGN = 0.72, FAR_SIGN = 0.25;
const CHOOSE_MS = 350;

type TowerState = 'working' | 'rest' | 'hibernated';
type SizedEl = HTMLElement & {
  __size?: { key: string; w: number; h: number };
  __on?: boolean;
  __nameEl?: HTMLElement | null;
};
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
  scale: { x?: number; y?: number; z?: number; set(x: number, y: number, z: number): void };
  position: { x?: number; y?: number; z?: number; set(x: number, y: number, z: number): void };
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
  circuitGoldIds?: Set<string>;
  circuitRinged?: Set<string>;
  circuitNear?: boolean;
  circuitLife?: { motions: Map<string, { sign?: string }> };
  circuitLeft?: Record<string, number>;
  circuitAsked?: string | null;
  circuitChoseAt?: number;
  circuitNamesCache?: CircuitNamesCache | null;
}
export interface PendingCircuitLabel {
  key: string;
  el: SizedEl;
  hum?: boolean;
  nx: number;
  ny: number;
  y: number;
}

const objectIds = new WeakMap<object, number>();
let nextObjectId = 1;

function objectId(obj: unknown): number {
  if (!obj || (typeof obj !== 'object' && typeof obj !== 'function')) return 0;
  let id = objectIds.get(obj);
  if (id === undefined) {
    id = nextObjectId++;
    objectIds.set(obj, id);
  }
  return id;
}

function nameSpanOf(el: SizedEl): HTMLElement | null {
  const cached = el.__nameEl;
  if (cached && typeof el.contains === 'function' && el.contains(cached) && cached.classList.contains('gl-name')) return cached;
  const first = el.firstChild;
  if (!first || (first.nodeType === 3 && !first.nextSibling)) {
    el.__nameEl = null;
    return null;
  }
  const found = typeof el.querySelector === 'function' ? el.querySelector('.gl-name') as HTMLElement | null : null;
  el.__nameEl = found;
  return found;
}

// el: a label; returns its size, read again when what it shows changes.
function sizeOf(el: SizedEl): { w: number; h: number } {
  const hovered = el.classList.contains('hovered');
  const name = nameSpanOf(el);
  const text = !hovered && name ? name.textContent : el.textContent;
  const sign = hovered ? name?.dataset.sign : undefined;
  const key = [el.className, el.dataset.circuit, el.dataset.ctxNature, text, sign].join('|');
  if (el.__size?.key !== key) el.__size = { key, w: el.offsetWidth || 60, h: el.offsetHeight || 16 };
  return el.__size;
}

function readMatrix(mat: unknown): CircuitMatrixSnapshot {
  if (!mat || typeof mat !== 'object') return { id: 0, elements: null };
  const id = objectId(mat);
  const raw = (mat as { elements?: ArrayLike<number> }).elements;
  if (!raw || typeof raw.length !== 'number') return { id, elements: null };
  const elements = new Array<number>(raw.length);
  for (let i = 0; i < raw.length; i++) elements[i] = raw[i];
  return { id, elements };
}

function readCamera(cam: ReturnType<CircuitNameGraph['G']['camera']> | null | undefined): CircuitCameraSnapshot {
  const pos = cam?.position as { x?: number; y?: number; z?: number } | null | undefined;
  return {
    id: objectId(cam),
    fov: cam?.fov,
    x: pos?.x,
    y: pos?.y,
    z: pos?.z,
    matrixWorldInverse: readMatrix(cam?.matrixWorldInverse),
    projectionMatrix: readMatrix(cam?.projectionMatrix),
  };
}

function towerStateOf(n: CircuitNameNode, sceneState: string): TowerState {
  if (n.__lit) return 'working';
  return sceneState === 'hibernated' || n.sess?.state === 'hibernated' ? 'hibernated' : 'rest';
}

function readLabelFields(el: SizedEl, key: string, hover: string | null, leftAt: Record<string, number>) {
  const hovered = key === hover;
  const name = nameSpanOf(el);
  const text = (!hovered && name ? name.textContent : el.textContent) ?? '';
  return {
    className: el.className || '',
    text,
    datasetCircuit: el.dataset.circuit,
    datasetCtxNature: el.dataset.ctxNature,
    datasetTie: el.dataset.tie,
    datasetSign: name ? (name.dataset.sign ?? '') : undefined,
    overflow: el.style.overflow || '',
    opacity: el.style.opacity || '',
    transition: el.style.transition || '',
    transform: el.style.transform || '',
    shown: !!el.__on,
    leftAtMs: leftAt[key],
  };
}

function captureSnapshot(
  g: CircuitNameGraph,
  pending: PendingCircuitLabel[],
  ctx: {
    width: number;
    height: number;
    zone: { haut: number; bas: number };
    hover: string | null;
    chosen: string | null;
    meId: string | null;
    light: boolean;
    lang: string;
    leftAt: Record<string, number>;
    plates: CircuitPlateSnapshot[];
  },
): { snapshot: CircuitNamesSnapshot; towers: CircuitTowerSnapshot[]; pendingSnaps: CircuitPendingSnapshot[] } {
  const towers: CircuitTowerSnapshot[] = [];
  for (const v of g.aviz.values()) {
    const n = v.n;
    const hasSess = !!n.sess;
    towers.push({
      id: n.id,
      hasSess,
      sessState: n.sess?.state ?? '',
      agentType: n.sess?.agent_type ?? '',
      sceneState: hasSess ? sessionSceneState(n as unknown as Parameters<typeof sessionSceneState>[0]) : '',
      x: n.x,
      y: n.y,
      z: n.z,
      lit: !!n.__lit,
      width: n.__width || 0,
      head: !!n.__head,
      rank: n.__rank || 0,
      visible: !!v.grp?.visible,
      dim: !!v.dim,
      signId: v.circuitSign ? objectId(v.circuitSign) : 0,
      motionSign: g.circuitLife?.motions.get(n.id)?.sign ?? '',
    });
  }
  const pendingSnaps: CircuitPendingSnapshot[] = [];
  for (const p of pending) {
    const n = g.nodes.get(p.key);
    const fields = readLabelFields(p.el, p.key, ctx.hover, ctx.leftAt);
    pendingSnaps.push({
      key: p.key,
      elId: objectId(p.el),
      hum: !!p.hum,
      nx: p.nx,
      ny: p.ny,
      y: p.y,
      hasNode: !!n,
      nodeX: n?.x,
      nodeY: n?.y,
      nodeZ: n?.z,
      sessionId: n?.sess?.session_id,
      head: !!n?.__head,
      rank: n?.__rank || 0,
      width: n?.__width || 0,
      invite: !!n?.invite,
      teammate: !!n?.teammate,
      online: !!n && isHumanOnline(n.presence),
      humanScaleX: g.hviz?.get(p.key)?.sph?.scale?.x || 0,
      near: !!g.nbrs?.has(p.key),
      gold: !!g.circuitGoldIds?.has(p.key),
      ringed: !!g.circuitRinged?.has(p.key),
      ...fields,
    });
  }
  const plateSnaps = ctx.plates.map((q) => ({ g: q.g, d: q.d, h2: q.h2, b: q.b }));
  const snapshot: CircuitNamesSnapshot = {
    camera: readCamera(g.G.camera()),
    width: ctx.width,
    height: ctx.height,
    zoneTop: ctx.zone.haut,
    zoneBottom: ctx.zone.bas,
    hover: ctx.hover,
    chosen: ctx.chosen,
    sheetSession: g.sheetSession ?? null,
    meId: ctx.meId,
    light: ctx.light,
    lang: ctx.lang,
    circuitAsked: g.circuitAsked ?? null,
    circuitChoseAt: g.circuitChoseAt,
    circuitLeftId: objectId(ctx.leftAt),
    circuitNear: !!g.circuitNear,
    plates: plateSnaps,
    towers,
    pending: pendingSnaps,
  };
  return { snapshot, towers, pendingSnaps };
}

function syncPostSnapshot(
  g: CircuitNameGraph,
  pending: PendingCircuitLabel[],
  hover: string | null,
  leftAt: Record<string, number>,
  captured: { snapshot: CircuitNamesSnapshot; towers: CircuitTowerSnapshot[]; pendingSnaps: CircuitPendingSnapshot[] },
) {
  captured.snapshot.circuitAsked = g.circuitAsked ?? null;
  captured.snapshot.circuitChoseAt = g.circuitChoseAt;
  captured.snapshot.circuitNear = !!g.circuitNear;
  let ti = 0;
  for (const v of g.aviz.values()) {
    if (ti < captured.towers.length) captured.towers[ti].signId = v.circuitSign ? objectId(v.circuitSign) : 0;
    ti++;
  }
  for (let i = 0; i < pending.length; i++) {
    Object.assign(captured.pendingSnaps[i], readLabelFields(pending[i].el, pending[i].key, hover, leftAt));
  }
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

function signSprite(g: CircuitNameGraph, v: CircuitNameVisual, light: boolean) {
  if (v.circuitSign) return v.circuitSign;
  const T = g.V.THREE;
  const sprite = v.circuitSign = new T.Sprite(new T.SpriteMaterial({ map: badge(g, toolOf(v.n.sess!.agent_type!), light),
    transparent: true, depthWrite: false, toneMapped: false }));
  sprite.renderOrder = 8;
  sprite.raycast = () => {};
  v.grp.add(sprite);
  return sprite;
}

function roofs(
  g: CircuitNameGraph,
  { width, height, top, light }: { width: number; height: number; top: number; light: boolean },
  nameHeight: (key: string) => number,
  towerStates: Map<string, TowerState>,
) {
  const cam = g.G.camera(), T = g.V.THREE;
  const tan = Math.tan(cam.fov * Math.PI / 360), lift = columnHead(0).ts * 0.42;
  const at = new T.Vector3(), clip = (x: number, y: number, z: number) =>
    new T.Vector4(x, y, z, 1).applyMatrix4(cam.matrixWorldInverse).applyMatrix4(cam.projectionMatrix);
  const out = new Map<string, { radius: number; state: TowerState; x: number; y: number; ahead: boolean }>();
  g.circuitNear = false;
  for (const v of g.aviz.values()) {
    const n = v.n;
    if (!n.sess || !Number.isFinite(n.x) || !v.grp.visible) continue;
    const roof = Math.max(0, n.y - lift);
    const radius = G5.columnRadius * (n.__width || 0) * (height / 2) / (Math.max(1, at.set(n.x, roof, n.z).distanceTo(cam.position)) * tan);
    const state = towerStates.get(n.id) ?? towerStateOf(n, sessionSceneState(n as unknown as Parameters<typeof sessionSceneState>[0]));
    const sign = circuitSignPx(state, radius);
    let y = roof;
    if (radius >= CIRCUIT_CLOSE_PX) {
      g.circuitNear ||= Math.abs(at.set(n.x, roof, n.z).project(cam).x) < 1 && Math.abs(at.y) < 1 && at.z < 1;
      const room = top + nameHeight(n.id) + sign * 2 + 5;
      y = roof * pinnedShare(clip(n.x, 0, n.z) as unknown as Parameters<typeof pinnedShare>[0], clip(n.x, roof, n.z) as unknown as Parameters<typeof pinnedShare>[1], 1 - room / height * 2);
    }
    const sprite = signSprite(g, v, light);
    const visible = sign > 0;
    if (sprite.visible !== visible) sprite.visible = visible;
    if (sign) {
      const side = sign * 2 * at.set(n.x, y, n.z).distanceTo(cam.position) * 2 * tan / height;
      if (sprite.scale.x !== side || sprite.scale.y !== side || sprite.scale.z !== 1) sprite.scale.set(side, side, 1);
      const posY = y + side * 0.42 - n.y;
      if (sprite.position.x !== 0 || sprite.position.y !== posY || sprite.position.z !== 0) sprite.position.set(0, posY, 0);
      const depthTest = y === roof;
      if (sprite.material.depthTest !== depthTest) sprite.material.depthTest = depthTest;
      const motionSign = g.circuitLife?.motions.get(n.id)?.sign;
      const opacity = circuitSignOpacity(!!v.dim, state, motionSign, { far: FAR_SIGN, still: STILL_SIGN });
      if (sprite.material.opacity !== opacity) sprite.material.opacity = opacity;
    }
    at.set(n.x, y, n.z).project(cam);
    out.set(n.id, { radius, state, x: (at.x + 1) / 2 * width, y: (1 - at.y) / 2 * height - sign * 2 - 5, ahead: at.z < 1 });
  }
  return out;
}

interface PreparedLabel {
  isMe: boolean;
  near: boolean;
  humanPolicy: ReturnType<typeof circuitHumanPolicy> | null;
  kind: Parameters<typeof circuitNamed>[0]['kind'];
  circuitKind: string;
  hovered: boolean;
  wasHovered: boolean;
  signLabel: string | null;
  willMutateSize: boolean;
}

function planPreparedLabels(
  g: CircuitNameGraph,
  pending: PendingCircuitLabel[],
  towerStates: Map<string, TowerState>,
  { width, hover, chosen, meId }: { width: number; hover: string | null; chosen: string | null; meId: string | null },
): Map<string, PreparedLabel> {
  const prepared = new Map<string, PreparedLabel>();
  for (const p of pending) {
    const n = g.nodes.get(p.key);
    if (!n) continue;
    const hovered = p.key === hover;
    const wasHovered = p.el.classList.contains('hovered');
    const near = !!g.nbrs?.has(p.key);
    const isMe = !!p.hum && (meId ? p.key === meId : !n.invite && !n.teammate);
    const humanPolicy = p.hum ? circuitHumanPolicy({
      isMe, invite: !!n.invite, teammate: !!n.teammate, online: isHumanOnline(n.presence),
      picked: p.key === hover || p.key === chosen, near, shown: !!p.el.__on, width,
    }) : null;
    const towerState = p.hum ? undefined : towerStates.get(p.key);
    let kind: Parameters<typeof circuitNamed>[0]['kind'];
    let signLabel: string | null = null;
    if (p.hum) kind = 'human';
    else if (towerState) {
      kind = towerState === 'working' ? 'working' : n.__head && n.__rank! > 0 ? 'lead' : towerState;
      const sign = g.circuitLife?.motions.get(n.id)?.sign;
      if (sign) signLabel = tp(`net.sign_${sign}`);
    } else {
      kind = g.circuitGoldIds?.has(p.key) ? 'human' : 'thread';
    }
    const circuitKind = humanPolicy ? humanPolicy.datasetCircuit : kind;
    const willMutateSize = wasHovered !== hovered
      || p.el.dataset.circuit !== circuitKind
      || (hovered && signLabel !== null && nameSpanOf(p.el)?.dataset.sign !== signLabel);
    prepared.set(p.key, { isMe, near, humanPolicy, kind, circuitKind, hovered, wasHovered, signLabel, willMutateSize });
  }
  return prepared;
}

function applyPreparedLabels(
  g: CircuitNameGraph,
  pending: PendingCircuitLabel[],
  prepared: Map<string, PreparedLabel>,
) {
  for (const p of pending) {
    const n = g.nodes.get(p.key), prep = prepared.get(p.key);
    if (!n || !prep) continue;
    if (prep.wasHovered !== prep.hovered) p.el.classList.toggle('hovered', prep.hovered);
    if (prep.hovered && !prep.wasHovered && n.sess && p.el.dataset.sig) {
      sessionTag(p.el, n.sess as unknown as Parameters<typeof sessionTag>[1]);
      p.el.__nameEl = undefined;
    }
    if (p.el.dataset.tie !== undefined) delete p.el.dataset.tie;
    if (p.el.style.overflow !== 'hidden') p.el.style.overflow = 'hidden';
    if (prep.signLabel !== null) {
      const name = nameSpanOf(p.el);
      if (name && name.dataset.sign !== prep.signLabel) name.dataset.sign = prep.signLabel;
    }
    if (p.el.dataset.circuit !== prep.circuitKind) p.el.dataset.circuit = prep.circuitKind;
  }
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
  const hoverKey = hover ?? null, chosen = g.hlNode?.id ?? null, meId = theHuman()?.id ?? null;
  const light = !!paletteScene().clair, lang = currentAppLanguage();
  const captured = captureSnapshot(g, pending, { width, height, zone, hover: hoverKey, chosen, meId, light, lang, leftAt, plates });
  if (circuitNamesCacheHit(g.circuitNamesCache, captured.snapshot, now)) return;

  const towerStates = new Map<string, TowerState>();
  for (const t of captured.towers) {
    if (!t.hasSess || !Number.isFinite(t.x) || !t.visible) continue;
    towerStates.set(t.id, t.lit ? 'working' : t.sceneState === 'hibernated' || t.sessState === 'hibernated' ? 'hibernated' : 'rest');
  }
  const prepared = planPreparedLabels(g, pending, towerStates, { width, hover: hoverKey, chosen, meId });
  const sizes = new Map<string, { w: number; h: number }>();
  for (const p of pending) {
    const prep = prepared.get(p.key);
    if (!prep || prep.willMutateSize) continue;
    sizes.set(p.key, sizeOf(p.el));
  }
  applyPreparedLabels(g, pending, prepared);
  for (const p of pending) {
    if (!sizes.has(p.key) && prepared.has(p.key)) sizes.set(p.key, sizeOf(p.el));
  }
  const towers = roofs(g, { width, height, top, light }, (key) => sizes.get(key)?.h || 16, towerStates);
  const cam = g.G.camera(), tan = Math.tan(cam.fov * Math.PI / 360), at = new g.V.THREE.Vector3();
  const names = [], humans = [];
  for (const p of pending) {
    const n = g.nodes.get(p.key), prep = prepared.get(p.key);
    if (!n || !prep) continue;
    const { w, h } = sizes.get(p.key) as { w: number; h: number };
    const tower = towers.get(p.key);
    const picked = p.key === hoverKey || p.key === chosen || (g.sheetSession != null && n.sess?.session_id === g.sheetSession);
    const { isMe, near, humanPolicy, kind } = prep;
    let x = p.nx, y = p.ny - THREAD_UP, radius;
    if (p.hum) { y = p.y; radius = 0; }
    else if (tower) { ({ x, y, radius } = tower); }
    else {
      const dist = Math.max(1, at.set(n.x, n.y, n.z).distanceTo(cam.position));
      radius = THREAD_HEAD * (height / 2) / (dist * tan);
      y = p.ny - threadClearancePx(CIRCUIT_VIA.out, dist, tan, height, THREAD_UP, 6);
    }
    const drawn = p.hum || !!tower || !!g.circuitRinged?.has(p.key);
    const gone = !!p.hum && !circuitOnImage(at.set(n.x, n.y, n.z).project(cam));
    const named = humanPolicy ? humanPolicy.named
      : circuitNamed({ kind, radius, picked: picked || (near && !!chosen), unrelated: !!chosen && !near, drawn });
    const left = Math.min(Math.max(x - w / 2, MARGIN), width - w - MARGIN);
    const forced = humanPolicy ? humanPolicy.forced : (p.key === hoverKey || p.key === chosen);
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
  const asked = `${hoverKey}|${chosen ?? undefined}|${pending.length}`;
  const choose = asked !== g.circuitAsked || now - g.circuitChoseAt! >= CHOOSE_MS;
  if (choose) { g.circuitAsked = asked; g.circuitChoseAt = now; }
  const placed = new Set(choose ? placeNames(free, leftAt, now) : names.filter((n) => n.on && !n.forced && n.el.__on).map((n) => n.id));
  for (const name of names) {
    const on = name.forced ? name.on : placed.has(name.id);
    const { el, box } = name;
    if (el.__on && !on && nameMayReturn(leftAt[name.id], now)) leftAt[name.id] = now;
    el.__on = on;
    const transition = on ? 'opacity .12s' : 'none';
    if (el.style.transition !== transition) el.style.transition = transition;
    const opacity = on ? '' : '0';
    if (el.style.opacity !== opacity) el.style.opacity = opacity;
    if (on) {
      const transform = `translate(${Math.round(box.x + box.w / 2)}px, ${Math.round(box.y + box.h)}px) translate(-50%, -100%)`;
      if (el.style.transform !== transform) el.style.transform = transform;
    }
  }
  const nextDueMs = nextCircuitNamesDueMs({
    free: free.map((item) => ({ id: item.id, box: item.box, shown: placed.has(item.id) })),
    leftAt,
    choseAtMs: Number.isFinite(g.circuitChoseAt) ? (g.circuitChoseAt as number) : now,
    choseNow: choose,
    nowMs: now,
    chooseMs: CHOOSE_MS,
  });
  syncPostSnapshot(g, pending, hoverKey, leftAt, captured);
  g.circuitNamesCache = { snapshot: captured.snapshot, nextDueMs, computedAtMs: now };
}
